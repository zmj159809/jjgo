package secret

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestNewIDAndValidation(t *testing.T) {
	id1, err := NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	id2, err := NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if !IsValidID(id1) || !IsValidID(id2) {
		t.Fatalf("generated IDs invalid: %q, %q", id1, id2)
	}
	if id1 == id2 {
		t.Fatalf("expected distinct random IDs, got %q", id1)
	}
	for _, bad := range []string{"", "abc", strings.ToUpper(id1), id1 + "0", strings.Replace(id1, id1[:1], "g", 1)} {
		if IsValidID(bad) {
			t.Errorf("IsValidID(%q) = true, want false", bad)
		}
	}
}

func TestRefAndTargetValidation(t *testing.T) {
	id, err := NewID()
	if err != nil {
		t.Fatal(err)
	}
	r := Ref{Version: RefVersion, Backend: BackendKeychain, ID: id}
	if err := r.Validate(); err != nil {
		t.Fatalf("valid keychain ref rejected: %v", err)
	}
	if err := r.ValidateForBackend(BackendSecretService); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("cross-backend ref err = %v, want ErrUnsupportedPlatform", err)
	}
	if err := (Ref{Version: 2, Backend: BackendKeychain, ID: id}).Validate(); !errors.Is(err, ErrVersionMismatch) {
		t.Fatalf("bad version err = %v, want ErrVersionMismatch", err)
	}
	if err := (Ref{Version: RefVersion, Backend: BackendDPAPI, ID: id}).Validate(); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("DPAPI ref err = %v, want ErrInvalidInput", err)
	}

	digest, err := AITargetDigest("openai_compat", "https://api.openai.com/v1/chat/completions")
	if err != nil {
		t.Fatalf("AITargetDigest: %v", err)
	}
	sum := sha256.Sum256([]byte("openai_compat\nhttps://api.openai.com/v1/chat/completions"))
	want := hex.EncodeToString(sum[:])
	if digest != want {
		t.Fatalf("AITargetDigest = %q, want %q", digest, want)
	}
	if _, err := AITargetDigest("openai_compat", "https://example.com\nfoo"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("URL with newline err = %v, want ErrInvalidInput", err)
	}
	if err := ValidateTarget(PurposeGitHubPAT, digest); !errors.Is(err, ErrTargetMismatch) {
		t.Fatalf("AI digest accepted for GitHub purpose: %v", err)
	}
	if err := ValidateTarget(PurposeAIKey, GitHubPATTarget()); !errors.Is(err, ErrTargetMismatch) {
		t.Fatalf("GitHub target accepted for AI purpose: %v", err)
	}
	acct, err := AccountName(PurposeAIKey, digest, id)
	if err != nil {
		t.Fatalf("AccountName: %v", err)
	}
	if strings.Contains(acct, "api.openai.com") || acct != digest+":"+id {
		t.Fatalf("unexpected account name: %q", acct)
	}
}

func TestValidateSecretValueNeverLeaksSecret(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"space", "sk-secret value"},
		{"newline", "sk-secret\nvalue"},
		{"tab", "sk-secret\tvalue"},
		{"ctrl", "sk-secret\x00value"},
		{"invalid_utf8", "sk-\xffsecret"},
		{"too_long", strings.Repeat("a", MaxSecretBytes+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSecretValue([]byte(tc.raw))
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("err = %v, want ErrInvalidInput", err)
			}
			if tc.raw != "" && strings.Contains(err.Error(), tc.raw) {
				t.Fatalf("error leaked secret value: %q", err.Error())
			}
		})
	}
	if err := ValidateSecretValue([]byte("sk-valid-synthetic-token-123")); err != nil {
		t.Fatalf("valid secret rejected: %v", err)
	}
}

func TestStoredItemValidation(t *testing.T) {
	id, _ := NewID()
	if err := (StoredItem{}).Validate(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty item err = %v, want ErrNotFound", err)
	}
	if err := (StoredItem{Ciphertext: "abc", Ref: &Ref{Version: 1, Backend: BackendKeychain, ID: id}}).Validate(); !errors.Is(err, ErrConflict) {
		t.Fatalf("dual item err = %v, want ErrConflict", err)
	}
}

func TestUnavailableStore(t *testing.T) {
	store := NewUnavailableStore(BackendKeychain, "test unavailable")
	avail := store.Available(context.Background(), InteractionNone)
	if avail.Status != StatusUnavailable {
		t.Fatalf("status = %q, want %q", avail.Status, StatusUnavailable)
	}
	if _, err := store.Set(context.Background(), SetRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Secret: []byte("tok")}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Set err = %v, want ErrUnavailable", err)
	}
	if _, err := store.Get(context.Background(), GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Item: StoredItem{Ciphertext: "x"}}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Get err = %v, want ErrUnavailable", err)
	}
	id, _ := NewID()
	if err := store.Delete(context.Background(), DeleteRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Ref: Ref{Version: 1, Backend: BackendKeychain, ID: id}}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Delete err = %v, want ErrUnavailable", err)
	}
}

func TestPlatformStoreContractMetadata(t *testing.T) {
	store := NewPlatformStore()
	avail := store.Available(context.Background(), InteractionNone)
	wantBackend := PlatformBackend()
	if avail.Backend != wantBackend {
		t.Fatalf("backend = %q, want %q", avail.Backend, wantBackend)
	}
	if avail.UsesRef != wantBackend.SupportsRef() {
		t.Fatalf("usesRef = %v, want %v", avail.UsesRef, wantBackend.SupportsRef())
	}
	if wantBackend == BackendDPAPI && avail.Status != StatusAvailable {
		t.Fatalf("Windows DPAPI status = %q, want %q", avail.Status, StatusAvailable)
	}
}

type memKey struct {
	purpose Purpose
	account string
}

type memStore struct {
	mu      sync.Mutex
	backend Backend
	items   map[memKey][]byte
}

func newMemStore(backend Backend) *memStore {
	return &memStore{backend: backend, items: make(map[memKey][]byte)}
}

func (m *memStore) Available(context.Context, InteractionPolicy) Availability {
	return Availability{Status: StatusAvailable, Backend: m.backend, UsesRef: m.backend.SupportsRef()}
}

func (m *memStore) Set(_ context.Context, req SetRequest) (StoredItem, error) {
	if err := req.Validate(m.backend.SupportsRef()); err != nil {
		return StoredItem{}, err
	}
	acct, err := AccountName(req.Purpose, req.Target, req.EntryID)
	if err != nil {
		return StoredItem{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey{purpose: req.Purpose, account: acct}
	if _, exists := m.items[k]; exists {
		return StoredItem{}, &Error{Kind: ErrConflict, Backend: m.backend, Op: "set", Detail: "entry already exists"}
	}
	m.items[k] = bytes.Clone(req.Secret)
	ref := Ref{Version: RefVersion, Backend: m.backend, ID: req.EntryID}
	return StoredItem{Ref: &ref}, nil
}

func (m *memStore) Get(_ context.Context, req GetRequest) ([]byte, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if err := req.Item.Ref.ValidateForBackend(m.backend); err != nil {
		return nil, err
	}
	acct, err := AccountName(req.Purpose, req.Target, req.Item.Ref.ID)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	val, ok := m.items[memKey{purpose: req.Purpose, account: acct}]
	if !ok {
		return nil, &Error{Kind: ErrNotFound, Backend: m.backend, Op: "get"}
	}
	return bytes.Clone(val), nil
}

func (m *memStore) Delete(_ context.Context, req DeleteRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}
	if err := req.Ref.ValidateForBackend(m.backend); err != nil {
		return err
	}
	acct, err := AccountName(req.Purpose, req.Target, req.Ref.ID)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, memKey{purpose: req.Purpose, account: acct})
	return nil
}

func TestStoreIsolationContract(t *testing.T) {
	ctx := context.Background()
	store := newMemStore(BackendSecretService)
	ghID, _ := NewID()
	aiID, _ := NewID()
	aiTarget, err := AITargetDigest("openai_compat", "https://github.com/v1/chat/completions")
	if err != nil {
		t.Fatal(err)
	}

	ghItem, err := store.Set(ctx, SetRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), EntryID: ghID, Secret: []byte("gh-synthetic")})
	if err != nil {
		t.Fatal(err)
	}
	aiItem, err := store.Set(ctx, SetRequest{Purpose: PurposeAIKey, Target: aiTarget, EntryID: aiID, Secret: []byte("ai-synthetic")})
	if err != nil {
		t.Fatal(err)
	}

	// Cross-purpose read must fail even with a valid ref.
	if _, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: aiTarget, Item: ghItem}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-purpose Get err = %v, want ErrNotFound", err)
	}
	// Wrong AI target digest must fail.
	otherTarget, _ := AITargetDigest("anthropic", "https://api.anthropic.com/v1/messages")
	if _, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: otherTarget, Item: aiItem}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong-target Get err = %v, want ErrNotFound", err)
	}

	gotGH, err := store.Get(ctx, GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Item: ghItem})
	if err != nil || string(gotGH) != "gh-synthetic" {
		t.Fatalf("GitHub Get = (%q, %v)", gotGH, err)
	}
	// Delete is idempotent and scoped to exact ID.
	if err := store.Delete(ctx, DeleteRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Ref: *ghItem.Ref}); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, DeleteRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Ref: *ghItem.Ref}); err != nil {
		t.Fatalf("second Delete failed: %v", err)
	}
	gotAI, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: aiTarget, Item: aiItem})
	if err != nil || string(gotAI) != "ai-synthetic" {
		t.Fatalf("AI entry affected by GitHub delete: (%q, %v)", gotAI, err)
	}
}
