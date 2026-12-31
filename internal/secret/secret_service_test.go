package secret

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeOwnerSub struct {
	ch     chan ssOwnerChange
	closed bool
	mu     sync.Mutex
}

func newFakeOwnerSub() *fakeOwnerSub { return &fakeOwnerSub{ch: make(chan ssOwnerChange, 4)} }
func (s *fakeOwnerSub) Events() <-chan ssOwnerChange { return s.ch }
func (s *fakeOwnerSub) Close(context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
}

type fakePromptSub struct {
	ch     chan ssPromptEvent
	closed bool
	mu     sync.Mutex
}

func newFakePromptSub() *fakePromptSub { return &fakePromptSub{ch: make(chan ssPromptEvent, 4)} }
func (s *fakePromptSub) Events() <-chan ssPromptEvent { return s.ch }
func (s *fakePromptSub) Close(context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
}

type fakeSSItem struct {
	path   string
	attrs  map[string]string
	locked bool
	secret []byte
}

type fakeSSClient struct {
	mu             sync.Mutex
	owner          string
	ownerErr       error
	defaultCol     string
	colLocked      bool
	sessionPath    string
	sessionErr     error
	items          map[string]*fakeSSItem
	nextID         int
	sessionsClosed []string
	connClosed     bool
	ownerSubs      []*fakeOwnerSub
	promptSubs     []*fakePromptSub
	dismissed      []string
	promptHook     func(ctx context.Context, path string, sub *fakePromptSub, ownerSub *fakeOwnerSub) error
	disconnectCh   chan struct{}
	createHook     func(ctx context.Context, col, label string, attrs map[string]string, sec ssSecret) (bool, string, string, error)
	getSecretHook  func(ctx context.Context, itemPath string) (bool, ssSecret, error)
	unlockHook     func(ctx context.Context, paths []string) (bool, []string, string, error)
	deleteHook     func(ctx context.Context, path string) (bool, string, error)
	events         []string
	ownerChangeSeq int
}

func newFakeSSClient() *fakeSSClient {
	return &fakeSSClient{
		owner:       ":1.42",
		defaultCol:  "/org/freedesktop/secrets/collection/login",
		sessionPath: "/org/freedesktop/secrets/session/s1",
		items:       make(map[string]*fakeSSItem),
	}
}

func (f *fakeSSClient) GetNameOwner(context.Context, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ownerErr != nil {
		return "", f.ownerErr
	}
	return f.owner, nil
}

func (f *fakeSSClient) SubscribeOwnerChange(context.Context, string) (ssOwnerSub, error) {
	sub := newFakeOwnerSub()
	f.mu.Lock()
	f.ownerSubs = append(f.ownerSubs, sub)
	f.mu.Unlock()
	return sub, nil
}

func (f *fakeSSClient) OpenPlainSession(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sessionErr != nil {
		return "", f.sessionErr
	}
	return f.sessionPath, nil
}

func (f *fakeSSClient) CloseSession(_ context.Context, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessionsClosed = append(f.sessionsClosed, path)
	return nil
}

func (f *fakeSSClient) ReadAlias(context.Context, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.defaultCol, nil
}

func (f *fakeSSClient) GetBoolProperty(_ context.Context, path, iface, prop string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if prop != "Locked" {
		return false, &ssRPCError{Message: "unknown property"}
	}
	if iface == ssCollectionIface && path == f.defaultCol {
		return f.colLocked, nil
	}
	if item, ok := f.items[path]; ok {
		return item.locked, nil
	}
	return false, &ssRPCError{Name: "org.freedesktop.Secret.Error.NoSuchObject"}
}

func (f *fakeSSClient) SearchItems(_ context.Context, attrs map[string]string) ([]string, []string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var unlocked, locked []string
	for path, item := range f.items {
		match := true
		for k, v := range attrs {
			if item.attrs[k] != v {
				match = false
				break
			}
		}
		if match {
			if item.locked {
				locked = append(locked, path)
			} else {
				unlocked = append(unlocked, path)
			}
		}
	}
	return unlocked, locked, nil
}

func (f *fakeSSClient) Unlock(ctx context.Context, paths []string) ([]string, string, error) {
	f.mu.Lock()
	hook := f.unlockHook
	f.mu.Unlock()
	if hook != nil {
		if ok, u, p, err := hook(ctx, paths); ok {
			return u, p, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range paths {
		if p == f.defaultCol {
			f.colLocked = false
		}
		if item, ok := f.items[p]; ok {
			item.locked = false
		}
	}
	return paths, "/", nil
}

func (f *fakeSSClient) CreateItem(ctx context.Context, col, label string, attrs map[string]string, sec ssSecret) (string, string, error) {
	f.mu.Lock()
	hook := f.createHook
	f.mu.Unlock()
	if hook != nil {
		if ok, item, prompt, err := hook(ctx, col, label, attrs, sec); ok {
			return item, prompt, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	path := f.defaultCol + "/item" + string(rune('0'+f.nextID))
	cp := make(map[string]string, len(attrs))
	for k, v := range attrs {
		cp[k] = v
	}
	f.items[path] = &fakeSSItem{path: path, attrs: cp, secret: bytes.Clone(sec.Value)}
	return path, "/", nil
}

func (f *fakeSSClient) GetSecret(ctx context.Context, itemPath, sessionPath string) (ssSecret, error) {
	f.mu.Lock()
	hook := f.getSecretHook
	f.mu.Unlock()
	if hook != nil {
		if ok, sec, err := hook(ctx, itemPath); ok {
			return sec, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.items[itemPath]
	if !ok {
		return ssSecret{}, &ssRPCError{Name: "org.freedesktop.Secret.Error.NoSuchObject"}
	}
	return ssSecret{Session: sessionPath, Value: bytes.Clone(item.secret)}, nil
}

func (f *fakeSSClient) DeleteItem(ctx context.Context, itemPath string) (string, error) {
	f.mu.Lock()
	hook := f.deleteHook
	f.mu.Unlock()
	if hook != nil {
		if ok, prompt, err := hook(ctx, itemPath); ok {
			return prompt, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[itemPath]; !ok {
		return "/", &ssRPCError{Name: "org.freedesktop.Secret.Error.NoSuchObject"}
	}
	delete(f.items, itemPath)
	return "/", nil
}

func (f *fakeSSClient) SubscribePrompt(_ context.Context, _ string, _ string) (ssPromptSub, error) {
	sub := newFakePromptSub()
	f.mu.Lock()
	f.events = append(f.events, "subscribe_prompt")
	f.promptSubs = append(f.promptSubs, sub)
	f.mu.Unlock()
	return sub, nil
}

func (f *fakeSSClient) CallPrompt(ctx context.Context, promptPath string) error {
	f.mu.Lock()
	f.events = append(f.events, "call_prompt")
	hook := f.promptHook
	var pSub *fakePromptSub
	var oSub *fakeOwnerSub
	if len(f.promptSubs) > 0 {
		pSub = f.promptSubs[len(f.promptSubs)-1]
	}
	if len(f.ownerSubs) > 0 {
		oSub = f.ownerSubs[len(f.ownerSubs)-1]
	}
	f.mu.Unlock()
	if hook != nil {
		return hook(ctx, promptPath, pSub, oSub)
	}
	return nil
}

func (f *fakeSSClient) CallDismiss(_ context.Context, promptPath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dismissed = append(f.dismissed, promptPath)
	return nil
}

func (f *fakeSSClient) Disconnected() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.disconnectCh
}

func (f *fakeSSClient) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connClosed = true
	return nil
}

func assertSSCleanup(t *testing.T, c *fakeSSClient) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.connClosed {
		t.Fatal("D-Bus connection was not closed")
	}
	if len(c.sessionsClosed) != 1 || c.sessionsClosed[0] != c.sessionPath {
		t.Fatalf("session not closed: %v", c.sessionsClosed)
	}
	for i, s := range c.ownerSubs {
		s.mu.Lock()
		closed := s.closed
		s.mu.Unlock()
		if !closed {
			t.Fatalf("ownerSub[%d] not closed", i)
		}
	}
	for i, s := range c.promptSubs {
		s.mu.Lock()
		closed := s.closed
		s.mu.Unlock()
		if !closed {
			t.Fatalf("promptSub[%d] not closed", i)
		}
	}
}

func TestValidateLocalSessionBusAddress(t *testing.T) {
	for _, ok := range []string{
		"unix:path=/run/user/1000/bus",
		"unix:abstract=/tmp/dbus-abc123,guid=0123456789abcdef",
		"unix:path=/run/user/1000/bus;unix:abstract=/tmp/dbus-fallback",
	} {
		if err := validateLocalSessionBusAddress(ok); err != nil {
			t.Errorf("valid local bus rejected: %q -> %v", ok, err)
		}
	}
	for _, bad := range []string{
		"",
		"   ",
		"tcp:host=127.0.0.1,port=1234",
		"nonce-tcp:host=10.0.0.1,port=1234",
		"unixexec:path=/bin/sh",
		"autolaunch:",
		"unix:path=relative/bus",
		"unix:path=/run/user/1000/bus;tcp:host=evil,port=9999",
		"unix:path=/run/user/1000/bus,abstract=/tmp/dbus-both",
		"unix:guid=abc",
		"unix:dir=/tmp",
	} {
		if err := validateLocalSessionBusAddress(bad); !errors.Is(err, ErrUnavailable) {
			t.Errorf("bad bus accepted: %q -> %v", bad, err)
		}
	}
}

func TestSecretServiceAvailabilityAndErrors(t *testing.T) {
	ctx := context.Background()
	const localBus = "unix:path=/run/user/1000/bus"

	t.Run("missing_bus_no_dial", func(t *testing.T) {
		dialed := false
		st := newSecretServiceStore(func(string) string { return "" }, func(context.Context, string) (ssClient, error) {
			dialed = true
			return nil, errors.New("should not dial")
		})
		avail := st.Available(ctx, InteractionAllow)
		if avail.Status != StatusUnavailable || dialed {
			t.Fatalf("avail=%+v dialed=%v", avail, dialed)
		}
	})

	t.Run("missing_service_owner", func(t *testing.T) {
		c := newFakeSSClient()
		c.owner = ""
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		avail := st.Available(ctx, InteractionNone)
		if avail.Status != StatusUnavailable || !c.connClosed {
			t.Fatalf("avail=%+v connClosed=%v", avail, c.connClosed)
		}
	})

	t.Run("missing_default_collection", func(t *testing.T) {
		c := newFakeSSClient()
		c.defaultCol = "/"
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		avail := st.Available(ctx, InteractionNone)
		if avail.Status != StatusUnavailable {
			t.Fatalf("avail=%+v", avail)
		}
		assertSSCleanup(t, c)
	})

	t.Run("locked_default_collection_reports_needs_unlock", func(t *testing.T) {
		c := newFakeSSClient()
		c.colLocked = true
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		avail := st.Available(ctx, InteractionAllow)
		if avail.Status != StatusNeedsUnlock || !avail.UsesRef || avail.Backend != BackendSecretService {
			t.Fatalf("avail=%+v", avail)
		}
		assertSSCleanup(t, c)
	})
}

func TestSecretServiceRoundTripAndEdgeCases(t *testing.T) {
	const localBus = "unix:path=/run/user/1000/bus"
	id, _ := NewID()
	acct, _ := AccountName(PurposeGitHubPAT, GitHubTarget, id)
	attrs := map[string]string{ssAttrPurpose: PurposeGitHubPAT.ServiceName(), ssAttrAccount: acct}

	t.Run("set_get_delete_ok", func(t *testing.T) {
		c := newFakeSSClient()
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		item, err := st.Set(context.Background(), SetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, EntryID: id, Secret: []byte("ghp_synthetic_123")})
		if err != nil || item.Ref == nil || item.Ref.ID != id {
			t.Fatalf("Set = (%+v, %v)", item, err)
		}
		assertSSCleanup(t, c)

		c.connClosed = false
		c.sessionsClosed = nil
		c.ownerSubs = nil
		val, err := st.Get(context.Background(), GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Item: item})
		if err != nil || string(val) != "ghp_synthetic_123" {
			t.Fatalf("Get = (%q, %v)", val, err)
		}
		assertSSCleanup(t, c)

		c.connClosed = false
		c.sessionsClosed = nil
		c.ownerSubs = nil
		if err := st.Delete(context.Background(), DeleteRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Ref: *item.Ref}); err != nil {
			t.Fatalf("Delete = %v", err)
		}
		assertSSCleanup(t, c)

		// Delete missing entry succeeds cleanly.
		c.connClosed = false
		c.sessionsClosed = nil
		c.ownerSubs = nil
		if err := st.Delete(context.Background(), DeleteRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Ref: *item.Ref}); err != nil {
			t.Fatalf("second Delete = %v", err)
		}
		assertSSCleanup(t, c)
	})

	t.Run("locked_interaction_none_does_not_prompt", func(t *testing.T) {
		c := newFakeSSClient()
		c.items["/org/freedesktop/secrets/collection/login/i1"] = &fakeSSItem{path: "/org/freedesktop/secrets/collection/login/i1", attrs: attrs, locked: true, secret: []byte("tok")}
		prompted := false
		c.unlockHook = func(context.Context, []string) (bool, []string, string, error) {
			prompted = true
			return true, nil, "/", nil
		}
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		ref := Ref{Version: RefVersion, Backend: BackendSecretService, ID: id}
		if _, err := st.Get(context.Background(), GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Item: StoredItem{Ref: &ref}, Policy: InteractionNone}); !errors.Is(err, ErrLocked) || prompted {
			t.Fatalf("err=%v prompted=%v, want ErrLocked without prompt", err, prompted)
		}
		assertSSCleanup(t, c)
	})

	t.Run("unlock_prompt_subscribes_before_prompt_and_handles_dismissed", func(t *testing.T) {
		c := newFakeSSClient()
		c.items["/org/freedesktop/secrets/collection/login/i1"] = &fakeSSItem{path: "/org/freedesktop/secrets/collection/login/i1", attrs: attrs, locked: true, secret: []byte("tok")}
		const promptPath = "/org/freedesktop/secrets/prompt/p1"
		c.unlockHook = func(context.Context, []string) (bool, []string, string, error) {
			return true, nil, promptPath, nil
		}
		c.promptHook = func(_ context.Context, path string, sub *fakePromptSub, _ *fakeOwnerSub) error {
			sub.ch <- ssPromptEvent{Sender: c.owner, Path: path, Dismissed: true}
			return nil
		}
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		ref := Ref{Version: RefVersion, Backend: BackendSecretService, ID: id}
		if _, err := st.Get(context.Background(), GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Item: StoredItem{Ref: &ref}, Policy: InteractionAllow}); !errors.Is(err, ErrCanceled) {
			t.Fatalf("err = %v, want ErrCanceled", err)
		}
		if len(c.events) < 2 || c.events[0] != "subscribe_prompt" || c.events[1] != "call_prompt" {
			t.Fatalf("prompt order violation: %v", c.events)
		}
		assertSSCleanup(t, c)
	})

	t.Run("ctx_cancel_sends_dismiss", func(t *testing.T) {
		c := newFakeSSClient()
		c.items["/org/freedesktop/secrets/collection/login/i1"] = &fakeSSItem{path: "/org/freedesktop/secrets/collection/login/i1", attrs: attrs, locked: true, secret: []byte("tok")}
		const promptPath = "/org/freedesktop/secrets/prompt/p2"
		c.unlockHook = func(context.Context, []string) (bool, []string, string, error) {
			return true, nil, promptPath, nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		c.promptHook = func(context.Context, string, *fakePromptSub, *fakeOwnerSub) error {
			cancel()
			return nil
		}
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		ref := Ref{Version: RefVersion, Backend: BackendSecretService, ID: id}
		if _, err := st.Get(ctx, GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Item: StoredItem{Ref: &ref}, Policy: InteractionAllow}); !errors.Is(err, ErrCanceled) {
			t.Fatalf("err = %v, want ErrCanceled", err)
		}
		if len(c.dismissed) != 1 || c.dismissed[0] != promptPath {
			t.Fatalf("expected Dismiss(%s), got %v", promptPath, c.dismissed)
		}
		assertSSCleanup(t, c)
	})

	t.Run("owner_change_aborts_prompt", func(t *testing.T) {
		c := newFakeSSClient()
		c.items["/org/freedesktop/secrets/collection/login/i1"] = &fakeSSItem{path: "/org/freedesktop/secrets/collection/login/i1", attrs: attrs, locked: true, secret: []byte("tok")}
		const promptPath = "/org/freedesktop/secrets/prompt/p3"
		c.unlockHook = func(context.Context, []string) (bool, []string, string, error) {
			return true, nil, promptPath, nil
		}
		c.promptHook = func(_ context.Context, _ string, _ *fakePromptSub, oSub *fakeOwnerSub) error {
			oSub.ch <- ssOwnerChange{Name: ssBusName, OldOwner: c.owner, NewOwner: ":1.999"}
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		ref := Ref{Version: RefVersion, Backend: BackendSecretService, ID: id}
		if _, err := st.Get(ctx, GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Item: StoredItem{Ref: &ref}, Policy: InteractionAllow}); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		assertSSCleanup(t, c)
	})

	t.Run("bus_disconnect_aborts_prompt", func(t *testing.T) {
		c := newFakeSSClient()
		c.disconnectCh = make(chan struct{})
		c.items["/org/freedesktop/secrets/collection/login/i1"] = &fakeSSItem{path: "/org/freedesktop/secrets/collection/login/i1", attrs: attrs, locked: true, secret: []byte("tok")}
		const promptPath = "/org/freedesktop/secrets/prompt/p4"
		c.unlockHook = func(context.Context, []string) (bool, []string, string, error) {
			return true, nil, promptPath, nil
		}
		c.promptHook = func(_ context.Context, _ string, _ *fakePromptSub, _ *fakeOwnerSub) error {
			close(c.disconnectCh)
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		ref := Ref{Version: RefVersion, Backend: BackendSecretService, ID: id}
		if _, err := st.Get(ctx, GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Item: StoredItem{Ref: &ref}, Policy: InteractionAllow}); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		assertSSCleanup(t, c)
	})

	t.Run("duplicate_match_across_unlocked_and_locked_returns_conflict", func(t *testing.T) {
		c := newFakeSSClient()
		c.items["/org/freedesktop/secrets/collection/login/a"] = &fakeSSItem{path: "/org/freedesktop/secrets/collection/login/a", attrs: attrs, locked: false, secret: []byte("tok1")}
		c.items["/org/freedesktop/secrets/collection/other/b"] = &fakeSSItem{path: "/org/freedesktop/secrets/collection/other/b", attrs: attrs, locked: true, secret: []byte("tok2")}
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		ref := Ref{Version: RefVersion, Backend: BackendSecretService, ID: id}
		if _, err := st.Get(context.Background(), GetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Item: StoredItem{Ref: &ref}, Policy: InteractionAllow}); !errors.Is(err, ErrConflict) {
			t.Fatalf("Get err = %v, want ErrConflict", err)
		}
		assertSSCleanup(t, c)

		c.connClosed = false
		c.sessionsClosed = nil
		c.ownerSubs = nil
		if err := st.Delete(context.Background(), DeleteRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, Ref: ref, Policy: InteractionAllow}); !errors.Is(err, ErrConflict) {
			t.Fatalf("Delete err = %v, want ErrConflict", err)
		}
		if len(c.items) != 2 {
			t.Fatalf("duplicate conflict must not delete entries, got %d", len(c.items))
		}
		assertSSCleanup(t, c)
	})

	t.Run("set_readback_mismatch", func(t *testing.T) {
		c := newFakeSSClient()
		c.getSecretHook = func(_ context.Context, path string) (bool, ssSecret, error) {
			return true, ssSecret{Session: c.sessionPath, Value: []byte("different-value")}, nil
		}
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		if _, err := st.Set(context.Background(), SetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, EntryID: id, Secret: []byte("expected-value")}); !errors.Is(err, ErrReadbackMismatch) {
			t.Fatalf("err = %v, want ErrReadbackMismatch", err)
		}
		assertSSCleanup(t, c)
	})

	t.Run("set_post_create_error_returns_unknown_outcome", func(t *testing.T) {
		c := newFakeSSClient()
		c.createHook = func(context.Context, string, string, map[string]string, ssSecret) (bool, string, string, error) {
			return true, "", "", &ssRPCError{Transport: true, Message: "connection reset"}
		}
		st := newSecretServiceStore(func(string) string { return localBus }, func(context.Context, string) (ssClient, error) { return c, nil })
		if _, err := st.Set(context.Background(), SetRequest{Purpose: PurposeGitHubPAT, Target: GitHubTarget, EntryID: id, Secret: []byte("expected-value")}); !errors.Is(err, ErrUnknownOutcome) {
			t.Fatalf("err = %v, want ErrUnknownOutcome", err)
		}
		assertSSCleanup(t, c)
	})
}
