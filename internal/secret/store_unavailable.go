package secret

import "context"

// Store accesses the OS-level credential store for the current user.
// Implementations must never log secrets, enumerate unrelated entries,
// or fall back to plaintext disk persistence.
//
// Set must write a new entry keyed by req.EntryID (for reference-based backends)
// without overwriting an already-active entry, and verify the written value by
// reading it back. Delete removes only the exact entry referenced by req.Ref and
// treats a missing entry as success.
type Store interface {
	Available(ctx context.Context, policy InteractionPolicy) Availability
	Set(ctx context.Context, req SetRequest) (StoredItem, error)
	Get(ctx context.Context, req GetRequest) ([]byte, error)
	Delete(ctx context.Context, req DeleteRequest) error
}

type unavailableStore struct {
	backend Backend
	reason  string
}

// NewUnavailableStore returns a Store that reports StatusUnavailable and fails
// all mutating/read operations without touching disk or prompting the user.
func NewUnavailableStore(backend Backend, reason string) Store {
	if reason == "" {
		reason = "platform credential backend is not configured"
	}
	return unavailableStore{backend: backend, reason: reason}
}

func (u unavailableStore) Available(context.Context, InteractionPolicy) Availability {
	return Availability{
		Status:  StatusUnavailable,
		Backend: u.backend,
		UsesRef: u.backend.SupportsRef(),
		Reason:  u.reason,
	}
}

func (u unavailableStore) Set(context.Context, SetRequest) (StoredItem, error) {
	return StoredItem{}, &Error{
		Kind:    ErrUnavailable,
		Backend: u.backend,
		Op:      "set",
		Detail:  u.reason,
	}
}

func (u unavailableStore) Get(context.Context, GetRequest) ([]byte, error) {
	return nil, &Error{
		Kind:    ErrUnavailable,
		Backend: u.backend,
		Op:      "get",
		Detail:  u.reason,
	}
}

func (u unavailableStore) Delete(context.Context, DeleteRequest) error {
	return &Error{
		Kind:    ErrUnavailable,
		Backend: u.backend,
		Op:      "delete",
		Detail:  u.reason,
	}
}
