//go:build windows

package secret

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestWindowsDPAPIRoundTripAndIsolation(t *testing.T) {
	ctx := context.Background()
	store := NewPlatformStore()

	avail := store.Available(ctx, InteractionNone)
	if avail.Status != StatusAvailable || avail.Backend != BackendDPAPI || avail.UsesRef {
		t.Fatalf("unexpected availability: %+v", avail)
	}

	// GitHub PAT uses raw DPAPI format (no envelope).
	const ghSecret = "ghp_synthetic_windows_pat_12345"
	ghItem, err := store.Set(ctx, SetRequest{
		Purpose: PurposeGitHubPAT,
		Target:  GitHubPATTarget(),
		Secret:  []byte(ghSecret),
	})
	if err != nil {
		t.Fatalf("Set GitHub PAT: %v", err)
	}
	if ghItem.Ciphertext == "" || ghItem.Ref != nil {
		t.Fatalf("unexpected GitHub item: %+v", ghItem)
	}
	if strings.Contains(ghItem.Ciphertext, ghSecret) {
		t.Fatal("GitHub ciphertext contains plaintext secret")
	}
	rawCipher, err := base64.StdEncoding.DecodeString(ghItem.Ciphertext)
	if err != nil {
		t.Fatalf("GitHub ciphertext not base64: %v", err)
	}
	rawPlain, err := UnprotectDPAPI(rawCipher)
	if err != nil {
		t.Fatalf("UnprotectDPAPI legacy raw check: %v", err)
	}
	if string(rawPlain) != ghSecret {
		t.Fatalf("legacy raw payload mismatch: got %q", rawPlain)
	}
	gotGH, err := store.Get(ctx, GetRequest{
		Purpose: PurposeGitHubPAT,
		Target:  GitHubPATTarget(),
		Item:    ghItem,
	})
	if err != nil || string(gotGH) != ghSecret {
		t.Fatalf("Get GitHub PAT = (%q, %v)", gotGH, err)
	}

	// AI key uses structured envelope with purpose and target digest.
	aiTarget, err := AITargetDigest("openai_compat", "https://api.example.com/v1/chat/completions")
	if err != nil {
		t.Fatal(err)
	}
	otherTarget, err := AITargetDigest("anthropic", "https://api.example.com/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	const aiSecret = "sk-synthetic-windows-ai-key-98765"
	aiItem, err := store.Set(ctx, SetRequest{
		Purpose: PurposeAIKey,
		Target:  aiTarget,
		Secret:  []byte(aiSecret),
	})
	if err != nil {
		t.Fatalf("Set AI key: %v", err)
	}
	if aiItem.Ciphertext == "" || aiItem.Ref != nil || strings.Contains(aiItem.Ciphertext, aiSecret) {
		t.Fatalf("unexpected AI item: %+v", aiItem)
	}
	gotAI, err := store.Get(ctx, GetRequest{
		Purpose: PurposeAIKey,
		Target:  aiTarget,
		Item:    aiItem,
	})
	if err != nil || string(gotAI) != aiSecret {
		t.Fatalf("Get AI key = (%q, %v)", gotAI, err)
	}

	// Wrong target digest must fail without returning secret bytes.
	if out, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: otherTarget, Item: aiItem}); !errors.Is(err, ErrTargetMismatch) || len(out) != 0 || strings.Contains(err.Error(), aiSecret) {
		t.Fatalf("wrong target Get = (%d bytes, %v), want ErrTargetMismatch", len(out), err)
	}
	// AI envelope rejected under GitHub PAT purpose.
	if out, err := store.Get(ctx, GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Item: aiItem}); !errors.Is(err, ErrTargetMismatch) || len(out) != 0 || strings.Contains(err.Error(), aiSecret) {
		t.Fatalf("AI-as-GitHub Get = (%d bytes, %v), want ErrTargetMismatch", len(out), err)
	}
	// Raw GitHub PAT blob rejected under AI purpose.
	if out, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: aiTarget, Item: ghItem}); !errors.Is(err, ErrCorrupt) || len(out) != 0 || strings.Contains(err.Error(), ghSecret) {
		t.Fatalf("GitHub-as-AI Get = (%d bytes, %v), want ErrCorrupt", len(out), err)
	}

	// Envelope version mismatch must return ErrVersionMismatch.
	v2Env, err := encodeAIEnvelope(PurposeAIKey, aiTarget, []byte(aiSecret))
	if err != nil {
		t.Fatal(err)
	}
	v2Env[len(aiEnvelopeMagic)] = 2
	v2Cipher, err := ProtectDPAPI(v2Env)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: aiTarget, Item: StoredItem{Ciphertext: base64.StdEncoding.EncodeToString(v2Cipher)}}); !errors.Is(err, ErrVersionMismatch) || len(out) != 0 {
		t.Fatalf("v2 envelope Get = (%d bytes, %v), want ErrVersionMismatch", len(out), err)
	}

	// Envelope with swapped purpose field must return ErrTargetMismatch.
	badPurposeEnv, err := encodeAIEnvelope(PurposeGitHubPAT, aiTarget, []byte(aiSecret))
	if err != nil {
		t.Fatal(err)
	}
	badPurposeCipher, err := ProtectDPAPI(badPurposeEnv)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: aiTarget, Item: StoredItem{Ciphertext: base64.StdEncoding.EncodeToString(badPurposeCipher)}}); !errors.Is(err, ErrTargetMismatch) || len(out) != 0 {
		t.Fatalf("wrong-purpose envelope Get = (%d bytes, %v), want ErrTargetMismatch", len(out), err)
	}

	// Truncated/corrupt/flipped ciphertext must fail cleanly.
	flippedCipher := bytes.Clone(rawCipher)
	flippedCipher[len(flippedCipher)-2] ^= 0xff
	corruptCases := []string{
		"not-base64!!!",
		base64.StdEncoding.EncodeToString(rawCipher[:len(rawCipher)/2]),
		base64.StdEncoding.EncodeToString(flippedCipher),
	}
	for _, bad := range corruptCases {
		if out, err := store.Get(ctx, GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Item: StoredItem{Ciphertext: bad}}); !errors.Is(err, ErrCorrupt) || len(out) != 0 {
			t.Fatalf("corrupt Get(%q) = (%d bytes, %v), want ErrCorrupt", bad[:min(len(bad), 12)], len(out), err)
		}
	}

	// Trailing garbage inside AI envelope must fail with ErrCorrupt.
	trailingEnv := append(bytes.Clone(v2Env[:]), 0x00)
	trailingEnv[len(aiEnvelopeMagic)] = aiEnvelopeVersion
	trailingCipher, err := ProtectDPAPI(trailingEnv)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: aiTarget, Item: StoredItem{Ciphertext: base64.StdEncoding.EncodeToString(trailingCipher)}}); !errors.Is(err, ErrCorrupt) || len(out) != 0 {
		t.Fatalf("trailing envelope Get = (%d bytes, %v), want ErrCorrupt", len(out), err)
	}

	// MaxSecretBytes AI key fits comfortably inside DPAPI limit.
	bigKey := bytes.Repeat([]byte("k"), MaxSecretBytes)
	bigItem, err := store.Set(ctx, SetRequest{Purpose: PurposeAIKey, Target: aiTarget, Secret: bigKey})
	if err != nil {
		t.Fatalf("Set MaxSecretBytes AI key: %v", err)
	}
	gotBig, err := store.Get(ctx, GetRequest{Purpose: PurposeAIKey, Target: aiTarget, Item: bigItem})
	if err != nil || !bytes.Equal(gotBig, bigKey) {
		t.Fatalf("Get MaxSecretBytes mismatch: len=%d err=%v", len(gotBig), err)
	}

	// Ref items are unsupported on Windows DPAPI.
	id, _ := NewID()
	if _, err := store.Get(ctx, GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Item: StoredItem{Ref: &Ref{Version: RefVersion, Backend: BackendKeychain, ID: id}}}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Ref Get err = %v, want ErrUnsupportedPlatform", err)
	}
	if err := store.Delete(ctx, DeleteRequest{Purpose: PurposeGitHubPAT, Target: GitHubPATTarget(), Ref: Ref{Version: RefVersion, Backend: BackendKeychain, ID: id}}); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Delete err = %v, want ErrUnsupportedPlatform", err)
	}
}
