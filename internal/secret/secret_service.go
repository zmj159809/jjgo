package secret

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"
)

const (
	ssBusName         = "org.freedesktop.secrets"
	ssServicePath     = "/org/freedesktop/secrets"
	ssDBusName        = "org.freedesktop.DBus"
	ssDBusPath        = "/org/freedesktop/DBus"
	ssServiceIface    = "org.freedesktop.Secret.Service"
	ssCollectionIface = "org.freedesktop.Secret.Collection"
	ssItemIface       = "org.freedesktop.Secret.Item"
	ssSessionIface    = "org.freedesktop.Secret.Session"
	ssPromptIface     = "org.freedesktop.Secret.Prompt"
	ssPropsIface      = "org.freedesktop.DBus.Properties"

	ssAttrPurpose  = "jjgo.purpose"
	ssAttrAccount  = "jjgo.account"
	ssDefaultAlias = "default"

	ssCleanupTimeout = 2 * time.Second
)

type ssSecret struct {
	Session     string
	Parameters  []byte
	Value       []byte
	ContentType string
}

type ssPromptEvent struct {
	Sender    string
	Path      string
	Dismissed bool
	Result    any // string object path, []string object paths, or nil/other
}

type ssOwnerChange struct {
	Name     string
	OldOwner string
	NewOwner string
}

type ssPromptSub interface {
	Events() <-chan ssPromptEvent
	Close(ctx context.Context)
}

type ssOwnerSub interface {
	Events() <-chan ssOwnerChange
	Close(ctx context.Context)
}

type ssClient interface {
	GetNameOwner(ctx context.Context, name string) (string, error)
	SubscribeOwnerChange(ctx context.Context, name string) (ssOwnerSub, error)
	OpenPlainSession(ctx context.Context) (sessionPath string, err error)
	CloseSession(ctx context.Context, sessionPath string) error
	ReadAlias(ctx context.Context, alias string) (collectionPath string, err error)
	GetBoolProperty(ctx context.Context, path, iface, prop string) (bool, error)
	SearchItems(ctx context.Context, attrs map[string]string) (unlocked []string, locked []string, err error)
	Unlock(ctx context.Context, paths []string) (unlocked []string, promptPath string, err error)
	CreateItem(ctx context.Context, collectionPath, label string, attrs map[string]string, sec ssSecret) (itemPath string, promptPath string, err error)
	GetSecret(ctx context.Context, itemPath, sessionPath string) (ssSecret, error)
	DeleteItem(ctx context.Context, itemPath string) (promptPath string, err error)
	SubscribePrompt(ctx context.Context, sender, promptPath string) (ssPromptSub, error)
	CallPrompt(ctx context.Context, promptPath string) error
	CallDismiss(ctx context.Context, promptPath string) error
	Disconnected() <-chan struct{}
	Close() error
}

// secretServiceErrorKind carries a classified error returned by the concrete
// D-Bus transport without coupling protocol logic to godbus types.
type ssRPCError struct {
	Name       string
	Transport  bool
	Message    string
	Underlying error
}

func (e *ssRPCError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Name != "" {
		return e.Name
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Underlying != nil {
		return e.Underlying.Error()
	}
	return "dbus rpc error"
}

func (e *ssRPCError) Unwrap() error { return e.Underlying }

type secretServiceStore struct {
	getenv func(string) string
	dial   func(ctx context.Context, addr string) (ssClient, error)
}

func newSecretServiceStore(getenv func(string) string, dial func(ctx context.Context, addr string) (ssClient, error)) Store {
	return &secretServiceStore{getenv: getenv, dial: dial}
}

// validateLocalSessionBusAddress accepts only explicit local Unix domain socket
// session bus addresses and rejects missing, remote, or launching transports.
func validateLocalSessionBusAddress(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "DBUS_SESSION_BUS_ADDRESS is not set"}
	}
	entries := strings.Split(addr, ";")
	validCount := 0
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "invalid empty D-Bus address entry"}
		}
		transport, rest, ok := strings.Cut(entry, ":")
		if !ok || transport != "unix" {
			return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "unsupported non-local D-Bus transport"}
		}
		hasPath := false
		hasAbstract := false
		for _, pair := range strings.Split(rest, ",") {
			if pair == "" {
				continue
			}
			k, v, ok := strings.Cut(pair, "=")
			if !ok || v == "" || strings.ContainsRune(v, 0) {
				return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "invalid unix D-Bus address parameter"}
			}
			switch k {
			case "path":
				if !strings.HasPrefix(v, "/") {
					return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "unix D-Bus socket path must be absolute"}
				}
				hasPath = true
			case "abstract":
				hasAbstract = true
			case "guid":
				// Optional bus GUID is permitted.
			default:
				return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "unsupported unix D-Bus address parameter"}
			}
		}
		if hasPath && hasAbstract {
			return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "unix D-Bus address cannot specify both path and abstract"}
		}
		if !hasPath && !hasAbstract {
			return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "unix D-Bus address missing socket endpoint"}
		}
		validCount++
	}
	if validCount == 0 {
		return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "bus", Detail: "DBUS_SESSION_BUS_ADDRESS has no valid local entry"}
	}
	return nil
}

type ssHandle struct {
	client      ssClient
	owner       string
	ownerSub    ssOwnerSub
	sessionPath string
}

func (s *secretServiceStore) openHandle(ctx context.Context, op string) (*ssHandle, error) {
	if err := checkSecretServiceCtx(ctx, op); err != nil {
		return nil, err
	}
	addr := ""
	if s.getenv != nil {
		addr = s.getenv("DBUS_SESSION_BUS_ADDRESS")
	}
	if err := validateLocalSessionBusAddress(addr); err != nil {
		return nil, err
	}
	if s.dial == nil {
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service transport unavailable"}
	}
	client, err := s.dial(ctx, addr)
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "failed to connect to local session bus", Cause: err}
	}
	cleanupConn := true
	defer func() {
		if cleanupConn {
			_ = client.Close()
		}
	}()

	owner, err := client.GetNameOwner(ctx, ssBusName)
	if err != nil || owner == "" {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "org.freedesktop.secrets service not available"}
	}
	ownerSub, err := client.SubscribeOwnerChange(ctx, ssBusName)
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "failed to watch Secret Service owner"}
	}
	cleanupOwner := true
	defer func() {
		if cleanupOwner {
			cctx, cancel := cleanupCtx()
			ownerSub.Close(cctx)
			cancel()
		}
	}()

	// Re-check owner after subscribing so an owner swap cannot slip through.
	ownerNow, err := client.GetNameOwner(ctx, ssBusName)
	if err != nil || ownerNow != owner {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service owner changed"}
	}

	sessionPath, err := client.OpenPlainSession(ctx)
	if err != nil || !isValidObjectPath(sessionPath) {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service plain session unavailable"}
	}

	cleanupConn = false
	cleanupOwner = false
	return &ssHandle{
		client:      client,
		owner:       owner,
		ownerSub:    ownerSub,
		sessionPath: sessionPath,
	}, nil
}

func (h *ssHandle) close() {
	cctx, cancel := cleanupCtx()
	defer cancel()
	if h.sessionPath != "" {
		_ = h.client.CloseSession(cctx, h.sessionPath)
		h.sessionPath = ""
	}
	if h.ownerSub != nil {
		h.ownerSub.Close(cctx)
		h.ownerSub = nil
	}
	_ = h.client.Close()
}

func (h *ssHandle) checkOwner(op string) error {
	if h.ownerSub == nil {
		return nil
	}
	for {
		select {
		case oc, ok := <-h.ownerSub.Events():
			if !ok {
				return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service session disconnected"}
			}
			if oc.Name == ssBusName && oc.NewOwner != h.owner {
				return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service owner changed"}
			}
		default:
			return nil
		}
	}
}

func (h *ssHandle) dismissPromptBestEffort(promptPath string) {
	if !isValidObjectPath(promptPath) {
		return
	}
	cctx, cancel := cleanupCtx()
	defer cancel()
	_ = h.client.CallDismiss(cctx, promptPath)
}

func (h *ssHandle) runPrompt(ctx context.Context, promptPath, op string, policy InteractionPolicy) (any, error) {
	if !isValidObjectPath(promptPath) {
		return nil, nil
	}
	if policy != InteractionAllow {
		h.dismissPromptBestEffort(promptPath)
		return nil, &Error{Kind: ErrLocked, Backend: BackendSecretService, Op: op, Detail: "interactive unlock required"}
	}
	if err := h.checkOwner(op); err != nil {
		h.dismissPromptBestEffort(promptPath)
		return nil, err
	}

	// Subscribe to Completed strictly BEFORE invoking Prompt to avoid missing fast completions.
	sub, err := h.client.SubscribePrompt(ctx, h.owner, promptPath)
	if err != nil {
		h.dismissPromptBestEffort(promptPath)
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, classifySSRPCError(err, op)
	}
	defer func() {
		cctx, cancel := cleanupCtx()
		sub.Close(cctx)
		cancel()
	}()

	if err := h.client.CallPrompt(ctx, promptPath); err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			h.dismissPromptBestEffort(promptPath)
			return nil, ctxErr
		}
		if ownerErr := h.checkOwner(op); ownerErr != nil {
			return nil, ownerErr
		}
		return nil, classifySSRPCError(err, op)
	}

	var ownerCh <-chan ssOwnerChange
	if h.ownerSub != nil {
		ownerCh = h.ownerSub.Events()
	}
	disconnectedCh := h.client.Disconnected()
	for {
		select {
		case ev, ok := <-sub.Events():
			if !ok {
				return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "prompt subscription closed"}
			}
			if ev.Sender != h.owner || ev.Path != promptPath {
				continue
			}
			if ev.Dismissed {
				return nil, &Error{Kind: ErrCanceled, Backend: BackendSecretService, Op: op, Detail: "prompt dismissed"}
			}
			return ev.Result, nil
		case oc, ok := <-ownerCh:
			if !ok {
				return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service session disconnected"}
			}
			if oc.Name == ssBusName && oc.NewOwner != h.owner {
				return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service owner changed"}
			}
		case <-disconnectedCh:
			return nil, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Detail: "Secret Service session disconnected"}
		case <-ctx.Done():
			h.dismissPromptBestEffort(promptPath)
			return nil, checkSecretServiceCtx(ctx, op)
		}
	}
}

func (h *ssHandle) ensureUnlocked(ctx context.Context, path, iface, op string, policy InteractionPolicy) error {
	locked, err := h.client.GetBoolProperty(ctx, path, iface, "Locked")
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return ctxErr
		}
		if ownerErr := h.checkOwner(op); ownerErr != nil {
			return ownerErr
		}
		return classifySSRPCError(err, op)
	}
	if !locked {
		return nil
	}
	if policy != InteractionAllow {
		return &Error{Kind: ErrLocked, Backend: BackendSecretService, Op: op, Detail: "entry or collection is locked"}
	}
	_, promptPath, err := h.client.Unlock(ctx, []string{path})
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return ctxErr
		}
		if ownerErr := h.checkOwner(op); ownerErr != nil {
			return ownerErr
		}
		return classifySSRPCError(err, op)
	}
	if isValidObjectPath(promptPath) {
		if _, err := h.runPrompt(ctx, promptPath, op, policy); err != nil {
			return err
		}
	}
	if err := h.checkOwner(op); err != nil {
		return err
	}
	// Re-check lock state strictly after unlock/prompt completes.
	stillLocked, err := h.client.GetBoolProperty(ctx, path, iface, "Locked")
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, op); ctxErr != nil {
			return ctxErr
		}
		return classifySSRPCError(err, op)
	}
	if stillLocked {
		return &Error{Kind: ErrLocked, Backend: BackendSecretService, Op: op, Detail: "target remained locked after unlock"}
	}
	return nil
}

func (s *secretServiceStore) Available(ctx context.Context, _ InteractionPolicy) Availability {
	if ctx != nil && ctx.Err() != nil {
		return Availability{Status: StatusUnknown, Backend: BackendSecretService, UsesRef: true, Reason: "availability check canceled"}
	}
	h, err := s.openHandle(ctx, "available")
	if err != nil {
		status := StatusUnavailable
		if errors.Is(err, ErrCanceled) || errors.Is(err, ErrTimeout) {
			status = StatusUnknown
		}
		return Availability{
			Status:  status,
			Backend: BackendSecretService,
			UsesRef: true,
			Reason:  err.Error(),
		}
	}
	defer h.close()

	colPath, err := h.client.ReadAlias(ctx, ssDefaultAlias)
	if err != nil || !isValidObjectPath(colPath) {
		status := StatusUnavailable
		reason := "default keyring collection is missing"
		if ctx != nil && ctx.Err() != nil {
			status = StatusUnknown
			reason = "availability check canceled"
		}
		return Availability{Status: status, Backend: BackendSecretService, UsesRef: true, Reason: reason}
	}
	locked, err := h.client.GetBoolProperty(ctx, colPath, ssCollectionIface, "Locked")
	if err != nil {
		status := StatusUnavailable
		reason := "failed to inspect default keyring collection"
		if ctx != nil && ctx.Err() != nil {
			status = StatusUnknown
			reason = "availability check canceled"
		}
		return Availability{Status: status, Backend: BackendSecretService, UsesRef: true, Reason: reason}
	}
	if locked {
		return Availability{Status: StatusNeedsUnlock, Backend: BackendSecretService, UsesRef: true, Reason: "default keyring collection is locked"}
	}
	return Availability{Status: StatusAvailable, Backend: BackendSecretService, UsesRef: true}
}

func (s *secretServiceStore) Set(ctx context.Context, req SetRequest) (StoredItem, error) {
	if err := checkSecretServiceCtx(ctx, "set"); err != nil {
		return StoredItem{}, err
	}
	if err := req.Validate(true); err != nil {
		return StoredItem{}, err
	}
	account, err := AccountName(req.Purpose, req.Target, req.EntryID)
	if err != nil {
		return StoredItem{}, err
	}
	attrs := map[string]string{
		ssAttrPurpose: req.Purpose.ServiceName(),
		ssAttrAccount: account,
	}
	h, err := s.openHandle(ctx, "set")
	if err != nil {
		return StoredItem{}, err
	}
	defer h.close()

	colPath, err := h.client.ReadAlias(ctx, ssDefaultAlias)
	if err != nil || !isValidObjectPath(colPath) {
		if ctxErr := checkSecretServiceCtx(ctx, "set"); ctxErr != nil {
			return StoredItem{}, ctxErr
		}
		return StoredItem{}, &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: "set", Detail: "default keyring collection is missing"}
	}
	unlocked, locked, err := h.client.SearchItems(ctx, attrs)
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, "set"); ctxErr != nil {
			return StoredItem{}, ctxErr
		}
		if ownerErr := h.checkOwner("set"); ownerErr != nil {
			return StoredItem{}, ownerErr
		}
		return StoredItem{}, classifySSRPCError(err, "set")
	}
	if len(mergeUniquePaths(unlocked, locked)) > 0 {
		return StoredItem{}, &Error{Kind: ErrConflict, Backend: BackendSecretService, Op: "set", Detail: "credential entry already exists"}
	}
	if err := h.ensureUnlocked(ctx, colPath, ssCollectionIface, "set", req.Policy); err != nil {
		return StoredItem{}, err
	}

	valCopy := bytes.Clone(req.Secret)
	defer clear(valCopy)
	label := "jjgo " + req.Purpose.ServiceName()
	itemPath, promptPath, err := h.client.CreateItem(ctx, colPath, label, attrs, ssSecret{
		Session:     h.sessionPath,
		Value:       valCopy,
		ContentType: "text/plain; charset=utf-8",
	})
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, "set"); ctxErr != nil {
			return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "context ended during item creation", Cause: ctxErr}
		}
		if ownerErr := h.checkOwner("set"); ownerErr != nil {
			return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "service owner changed during item creation", Cause: ownerErr}
		}
		var rpcErr *ssRPCError
		if errors.As(err, &rpcErr) && (rpcErr.Transport || rpcErr.Name == "org.freedesktop.DBus.Error.NoReply" || rpcErr.Name == "org.freedesktop.DBus.Error.Timeout") {
			return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "ambiguous error during item creation", Cause: err}
		}
		return StoredItem{}, classifySSRPCError(err, "set")
	}
	if isValidObjectPath(promptPath) {
		res, pErr := h.runPrompt(ctx, promptPath, "set", req.Policy)
		if pErr != nil {
			if errors.Is(pErr, ErrCanceled) && ctx.Err() == nil {
				// Explicit prompt dismissal reported cleanly by the service.
				return StoredItem{}, pErr
			}
			// Timeout, context cancel, disconnect, or owner change leaves creation outcome ambiguous.
			return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "prompt outcome unknown during item creation", Cause: pErr}
		}
		if p, ok := res.(string); ok && isValidObjectPath(p) {
			itemPath = p
		}
	}
	if !isValidObjectPath(itemPath) {
		return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "created item path missing"}
	}

	// Verify exact match and read back secret value before reporting success.
	unlocked, locked, err = h.client.SearchItems(ctx, attrs)
	if err != nil {
		return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "failed to verify created item", Cause: err}
	}
	matches := mergeUniquePaths(unlocked, locked)
	if len(matches) == 0 {
		return StoredItem{}, &Error{Kind: ErrReadbackMismatch, Backend: BackendSecretService, Op: "set", Detail: "created item missing on readback"}
	}
	if len(matches) > 1 {
		return StoredItem{}, &Error{Kind: ErrConflict, Backend: BackendSecretService, Op: "set", Detail: "duplicate items found on readback"}
	}
	if matches[0] != itemPath {
		return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "unexpected item path on readback"}
	}
	stillLocked, err := h.client.GetBoolProperty(ctx, itemPath, ssItemIface, "Locked")
	if err != nil || stillLocked {
		return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "created item cannot be read back"}
	}
	got, err := h.client.GetSecret(ctx, itemPath, h.sessionPath)
	if got.Value != nil {
		defer clear(got.Value)
	}
	if err != nil {
		return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendSecretService, Op: "set", Detail: "failed to read back created secret", Cause: err}
	}
	if subtle.ConstantTimeCompare(got.Value, valCopy) != 1 {
		return StoredItem{}, &Error{Kind: ErrReadbackMismatch, Backend: BackendSecretService, Op: "set", Detail: "created secret readback mismatch"}
	}
	if err := checkSecretServiceCtx(ctx, "set"); err != nil {
		return StoredItem{}, err
	}
	ref := Ref{Version: RefVersion, Backend: BackendSecretService, ID: req.EntryID}
	return StoredItem{Ref: &ref}, nil
}

func (s *secretServiceStore) Get(ctx context.Context, req GetRequest) ([]byte, error) {
	if err := checkSecretServiceCtx(ctx, "get"); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if req.Item.Ref == nil {
		return nil, &Error{Kind: ErrUnsupportedPlatform, Backend: BackendSecretService, Op: "get", Detail: "Linux Secret Service requires an external reference"}
	}
	if err := req.Item.Ref.ValidateForBackend(BackendSecretService); err != nil {
		return nil, err
	}
	account, err := AccountName(req.Purpose, req.Target, req.Item.Ref.ID)
	if err != nil {
		return nil, err
	}
	attrs := map[string]string{
		ssAttrPurpose: req.Purpose.ServiceName(),
		ssAttrAccount: account,
	}
	h, err := s.openHandle(ctx, "get")
	if err != nil {
		return nil, err
	}
	defer h.close()

	unlocked, locked, err := h.client.SearchItems(ctx, attrs)
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, "get"); ctxErr != nil {
			return nil, ctxErr
		}
		if ownerErr := h.checkOwner("get"); ownerErr != nil {
			return nil, ownerErr
		}
		return nil, classifySSRPCError(err, "get")
	}
	matches := mergeUniquePaths(unlocked, locked)
	if len(matches) == 0 {
		return nil, &Error{Kind: ErrNotFound, Backend: BackendSecretService, Op: "get"}
	}
	if len(matches) > 1 {
		return nil, &Error{Kind: ErrConflict, Backend: BackendSecretService, Op: "get", Detail: "multiple matching credential entries"}
	}
	itemPath := matches[0]
	if err := h.ensureUnlocked(ctx, itemPath, ssItemIface, "get", req.Policy); err != nil {
		return nil, err
	}
	sec, err := h.client.GetSecret(ctx, itemPath, h.sessionPath)
	if sec.Value != nil {
		defer clear(sec.Value)
	}
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, "get"); ctxErr != nil {
			return nil, ctxErr
		}
		if ownerErr := h.checkOwner("get"); ownerErr != nil {
			return nil, ownerErr
		}
		return nil, classifySSRPCError(err, "get")
	}
	if err := ValidateSecretValue(sec.Value); err != nil {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendSecretService, Op: "get", Detail: "stored Secret Service value is invalid"}
	}
	return bytes.Clone(sec.Value), nil
}

func (s *secretServiceStore) Delete(ctx context.Context, req DeleteRequest) error {
	if err := checkSecretServiceCtx(ctx, "delete"); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	if err := req.Ref.ValidateForBackend(BackendSecretService); err != nil {
		return err
	}
	account, err := AccountName(req.Purpose, req.Target, req.Ref.ID)
	if err != nil {
		return err
	}
	attrs := map[string]string{
		ssAttrPurpose: req.Purpose.ServiceName(),
		ssAttrAccount: account,
	}
	h, err := s.openHandle(ctx, "delete")
	if err != nil {
		return err
	}
	defer h.close()

	unlocked, locked, err := h.client.SearchItems(ctx, attrs)
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, "delete"); ctxErr != nil {
			return ctxErr
		}
		if ownerErr := h.checkOwner("delete"); ownerErr != nil {
			return ownerErr
		}
		return classifySSRPCError(err, "delete")
	}
	matches := mergeUniquePaths(unlocked, locked)
	if len(matches) == 0 {
		return nil
	}
	if len(matches) > 1 {
		return &Error{Kind: ErrConflict, Backend: BackendSecretService, Op: "delete", Detail: "multiple matching credential entries"}
	}
	itemPath := matches[0]
	if err := h.ensureUnlocked(ctx, itemPath, ssItemIface, "delete", req.Policy); err != nil {
		return err
	}
	promptPath, err := h.client.DeleteItem(ctx, itemPath)
	if err != nil {
		if ctxErr := checkSecretServiceCtx(ctx, "delete"); ctxErr != nil {
			return ctxErr
		}
		if ownerErr := h.checkOwner("delete"); ownerErr != nil {
			return ownerErr
		}
		var rpcErr *ssRPCError
		if errors.As(err, &rpcErr) && (rpcErr.Name == "org.freedesktop.Secret.Error.NoSuchObject" || rpcErr.Name == "org.freedesktop.DBus.Error.UnknownObject") {
			return nil
		}
		return classifySSRPCError(err, "delete")
	}
	if isValidObjectPath(promptPath) {
		if _, err := h.runPrompt(ctx, promptPath, "delete", req.Policy); err != nil {
			return err
		}
	}
	return nil
}

func mergeUniquePaths(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, p := range list {
			if !isValidObjectPath(p) {
				continue
			}
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

func isValidObjectPath(p string) bool {
	return p != "" && p != "/" && strings.HasPrefix(p, "/")
}

func classifySSRPCError(err error, op string) error {
	if err == nil {
		return nil
	}
	var se *Error
	if errors.As(err, &se) {
		return err
	}
	var rpcErr *ssRPCError
	if errors.As(err, &rpcErr) {
		switch rpcErr.Name {
		case "org.freedesktop.Secret.Error.IsLocked":
			return &Error{Kind: ErrLocked, Backend: BackendSecretService, Op: op, Detail: "Secret Service object is locked", Cause: err}
		case "org.freedesktop.Secret.Error.NoSuchObject", "org.freedesktop.DBus.Error.UnknownObject":
			return &Error{Kind: ErrNotFound, Backend: BackendSecretService, Op: op, Cause: err}
		case "org.freedesktop.DBus.Error.AccessDenied", "org.freedesktop.DBus.Error.AuthFailed":
			return &Error{Kind: ErrDenied, Backend: BackendSecretService, Op: op, Cause: err}
		case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner", "org.freedesktop.Secret.Error.NoSession":
			return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Cause: err}
		}
	}
	return &Error{Kind: ErrUnavailable, Backend: BackendSecretService, Op: op, Cause: err}
}

func checkSecretServiceCtx(ctx context.Context, op string) error {
	if ctx == nil {
		return nil
	}
	err := ctx.Err()
	if err == nil {
		return nil
	}
	kind := ErrCanceled
	if errors.Is(err, context.DeadlineExceeded) {
		kind = ErrTimeout
	}
	return &Error{Kind: kind, Backend: BackendSecretService, Op: op, Cause: err}
}

func cleanupCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), ssCleanupTimeout)
}
