//go:build darwin

package secret

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	cfStringEncodingUTF8 uint32 = 0x08000100

	errSecSuccess               int32 = 0
	errSecUserCanceled          int32 = -128
	errSecNotAvailable          int32 = -25291
	errSecAuthFailed            int32 = -25293
	errSecDuplicateItem         int32 = -25299
	errSecItemNotFound          int32 = -25300
	errSecInteractionNotAllowed int32 = -25308
	errSecDecode                int32 = -26275
	errSecMissingEntitlement    int32 = -34018
)

type darwinFuncs struct {
	once    sync.Once
	loadErr error

	// libc copy helper avoids unsafe.Pointer(uintptr) conversions for C memory reads.
	memcopy func(dst *byte, src uintptr, n uintptr)

	// CoreFoundation functions
	cfDictionaryCreate     func(allocator uintptr, keys, values *uintptr, numValues int, keyCB, valCB uintptr) uintptr
	cfStringCreateWithBytes func(allocator uintptr, data *byte, numBytes int, encoding uint32, isExternal uint8) uintptr
	cfDataCreate           func(allocator uintptr, data *byte, length int) uintptr
	cfDataGetBytePtr       func(theData uintptr) uintptr
	cfDataGetLength        func(theData uintptr) int
	cfArrayGetCount        func(theArray uintptr) int
	cfArrayGetValueAtIndex func(theArray uintptr, idx int) uintptr
	cfGetTypeID            func(cf uintptr) uintptr
	cfDataGetTypeID        func() uintptr
	cfArrayGetTypeID       func() uintptr
	cfRelease              func(cf uintptr)

	// Security.framework functions
	secItemAdd          func(attributes, result uintptr) int32
	secItemCopyMatching func(query uintptr, result *uintptr) int32
	secItemDelete       func(query uintptr) int32

	// CoreFoundation global values/structs
	kCFAllocatorDefault          uintptr
	kCFBooleanTrue               uintptr
	kCFBooleanFalse              uintptr
	kCFTypeDictionaryKeyCB       uintptr
	kCFTypeDictionaryValueCB     uintptr

	// Security.framework CFStringRef global constants (dereferenced pointers)
	kSecClass                    uintptr
	kSecClassGenericPassword     uintptr
	kSecAttrService              uintptr
	kSecAttrAccount              uintptr
	kSecAttrSynchronizable       uintptr
	kSecValueData                uintptr
	kSecReturnData               uintptr
	kSecMatchLimit               uintptr
	kSecMatchLimitAll            uintptr
	kSecUseAuthenticationContext uintptr

	// LocalAuthentication LAContext class and selectors
	laContextClass         objc.Class
	selAlloc               objc.SEL
	selInit                objc.SEL
	selSetInteractionNotOK objc.SEL
	selRelease             objc.SEL
}

var macFuncs darwinFuncs

func (f *darwinFuncs) derefSymPtr(sym uintptr) uintptr {
	var buf [8]byte
	f.memcopy(&buf[0], sym, uintptr(len(buf)))
	return uintptr(binary.NativeEndian.Uint64(buf[:]))
}

func loadDarwinFuncs() (*darwinFuncs, error) {
	macFuncs.once.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			macFuncs.loadErr = fmt.Errorf("load CoreFoundation: %w", err)
			return
		}
		sec, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			macFuncs.loadErr = fmt.Errorf("load Security.framework: %w", err)
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/LocalAuthentication.framework/LocalAuthentication", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
			macFuncs.loadErr = fmt.Errorf("load LocalAuthentication.framework: %w", err)
			return
		}
		bindFn := func(lib uintptr, name string, fn any) error {
			sym, err := purego.Dlsym(lib, name)
			if err != nil || sym == 0 {
				return fmt.Errorf("resolve %s", name)
			}
			purego.RegisterFunc(fn, sym)
			return nil
		}
		if err := bindFn(purego.RTLD_DEFAULT, "memcpy", &macFuncs.memcopy); err != nil {
			macFuncs.loadErr = err
			return
		}
		bindPtr := func(lib uintptr, name string, dst *uintptr) error {
			sym, err := purego.Dlsym(lib, name)
			if err != nil || sym == 0 {
				return fmt.Errorf("resolve %s", name)
			}
			*dst = macFuncs.derefSymPtr(sym)
			return nil
		}
		bindAddr := func(lib uintptr, name string, dst *uintptr) error {
			sym, err := purego.Dlsym(lib, name)
			if err != nil || sym == 0 {
				return fmt.Errorf("resolve %s", name)
			}
			*dst = sym
			return nil
		}

		for _, item := range []struct {
			lib  uintptr
			name string
			fn   any
		}{
			{cf, "CFDictionaryCreate", &macFuncs.cfDictionaryCreate},
			{cf, "CFStringCreateWithBytes", &macFuncs.cfStringCreateWithBytes},
			{cf, "CFDataCreate", &macFuncs.cfDataCreate},
			{cf, "CFDataGetBytePtr", &macFuncs.cfDataGetBytePtr},
			{cf, "CFDataGetLength", &macFuncs.cfDataGetLength},
			{cf, "CFArrayGetCount", &macFuncs.cfArrayGetCount},
			{cf, "CFArrayGetValueAtIndex", &macFuncs.cfArrayGetValueAtIndex},
			{cf, "CFGetTypeID", &macFuncs.cfGetTypeID},
			{cf, "CFDataGetTypeID", &macFuncs.cfDataGetTypeID},
			{cf, "CFArrayGetTypeID", &macFuncs.cfArrayGetTypeID},
			{cf, "CFRelease", &macFuncs.cfRelease},
			{sec, "SecItemAdd", &macFuncs.secItemAdd},
			{sec, "SecItemCopyMatching", &macFuncs.secItemCopyMatching},
			{sec, "SecItemDelete", &macFuncs.secItemDelete},
		} {
			if err := bindFn(item.lib, item.name, item.fn); err != nil {
				macFuncs.loadErr = err
				return
			}
		}

		for _, item := range []struct {
			lib  uintptr
			name string
			dst  *uintptr
		}{
			{cf, "kCFTypeDictionaryKeyCallBacks", &macFuncs.kCFTypeDictionaryKeyCB},
			{cf, "kCFTypeDictionaryValueCallBacks", &macFuncs.kCFTypeDictionaryValueCB},
		} {
			if err := bindAddr(item.lib, item.name, item.dst); err != nil {
				macFuncs.loadErr = err
				return
			}
		}

		// Global CFStringRef / CFBooleanRef / CFAllocatorRef symbols hold a pointer value;
		// dereference once to obtain the CFTypeRef handle.
		for _, item := range []struct {
			lib  uintptr
			name string
			dst  *uintptr
		}{
			{cf, "kCFAllocatorDefault", &macFuncs.kCFAllocatorDefault},
			{cf, "kCFBooleanTrue", &macFuncs.kCFBooleanTrue},
			{cf, "kCFBooleanFalse", &macFuncs.kCFBooleanFalse},
			{sec, "kSecClass", &macFuncs.kSecClass},
			{sec, "kSecClassGenericPassword", &macFuncs.kSecClassGenericPassword},
			{sec, "kSecAttrService", &macFuncs.kSecAttrService},
			{sec, "kSecAttrAccount", &macFuncs.kSecAttrAccount},
			{sec, "kSecAttrSynchronizable", &macFuncs.kSecAttrSynchronizable},
			{sec, "kSecValueData", &macFuncs.kSecValueData},
			{sec, "kSecReturnData", &macFuncs.kSecReturnData},
			{sec, "kSecMatchLimit", &macFuncs.kSecMatchLimit},
			{sec, "kSecMatchLimitAll", &macFuncs.kSecMatchLimitAll},
			{sec, "kSecUseAuthenticationContext", &macFuncs.kSecUseAuthenticationContext},
		} {
			if err := bindPtr(item.lib, item.name, item.dst); err != nil {
				macFuncs.loadErr = err
				return
			}
		}

		laCls := objc.GetClass("LAContext")
		if laCls == 0 {
			macFuncs.loadErr = errors.New("resolve LAContext class")
			return
		}
		macFuncs.laContextClass = laCls
		macFuncs.selAlloc = objc.RegisterName("alloc")
		macFuncs.selInit = objc.RegisterName("init")
		macFuncs.selSetInteractionNotOK = objc.RegisterName("setInteractionNotAllowed:")
		macFuncs.selRelease = objc.RegisterName("release")
	})
	if macFuncs.loadErr != nil {
		return nil, macFuncs.loadErr
	}
	return &macFuncs, nil
}

type darwinStore struct{}

// NewPlatformStore returns the macOS Keychain credential store backed by purego.
func NewPlatformStore() Store {
	return darwinStore{}
}

func (darwinStore) Available(ctx context.Context, _ InteractionPolicy) Availability {
	if ctx != nil && ctx.Err() != nil {
		return Availability{Status: StatusUnknown, Backend: BackendKeychain, UsesRef: true, Reason: "availability check canceled"}
	}
	if _, err := loadDarwinFuncs(); err != nil {
		return Availability{
			Status:  StatusUnavailable,
			Backend: BackendKeychain,
			UsesRef: true,
			Reason:  "macOS Keychain frameworks unavailable",
		}
	}
	return Availability{
		Status:  StatusAvailable,
		Backend: BackendKeychain,
		UsesRef: true,
	}
}

func (f *darwinFuncs) newCFString(s string) uintptr {
	if len(s) == 0 {
		return f.cfStringCreateWithBytes(f.kCFAllocatorDefault, nil, 0, cfStringEncodingUTF8, 0)
	}
	b := []byte(s)
	ref := f.cfStringCreateWithBytes(f.kCFAllocatorDefault, &b[0], len(b), cfStringEncodingUTF8, 0)
	runtime.KeepAlive(b)
	return ref
}

func (f *darwinFuncs) newCFData(data []byte) uintptr {
	if len(data) == 0 {
		return f.cfDataCreate(f.kCFAllocatorDefault, nil, 0)
	}
	ref := f.cfDataCreate(f.kCFAllocatorDefault, &data[0], len(data))
	runtime.KeepAlive(data)
	return ref
}

func (f *darwinFuncs) newCFDict(keys, vals []uintptr) uintptr {
	dict := f.cfDictionaryCreate(
		f.kCFAllocatorDefault,
		&keys[0],
		&vals[0],
		len(keys),
		f.kCFTypeDictionaryKeyCB,
		f.kCFTypeDictionaryValueCB,
	)
	runtime.KeepAlive(keys)
	runtime.KeepAlive(vals)
	return dict
}

func (f *darwinFuncs) newAuthContext(policy InteractionPolicy) objc.ID {
	raw := objc.ID(f.laContextClass).Send(f.selAlloc)
	if raw == 0 {
		return 0
	}
	ctxObj := raw.Send(f.selInit)
	if ctxObj == 0 {
		return 0
	}
	ctxObj.Send(f.selSetInteractionNotOK, policy == InteractionNone)
	return ctxObj
}

func (f *darwinFuncs) copyCFDataBytes(ref uintptr) ([]byte, error) {
	if ref == 0 {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendKeychain, Op: "get", Detail: "empty keychain data"}
	}
	n := f.cfDataGetLength(ref)
	if n <= 0 || n > MaxSecretBytes {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendKeychain, Op: "get", Detail: "keychain data length out of bounds"}
	}
	ptr := f.cfDataGetBytePtr(ref)
	if ptr == 0 {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendKeychain, Op: "get", Detail: "keychain data pointer is nil"}
	}
	out := make([]byte, n)
	f.memcopy(&out[0], ptr, uintptr(n))
	runtime.KeepAlive(out)
	return out, nil
}

func mapDarwinOSStatus(status int32, op string) error {
	var kind error
	var detail string
	switch status {
	case errSecSuccess:
		return nil
	case errSecItemNotFound:
		kind = ErrNotFound
	case errSecDuplicateItem:
		kind = ErrConflict
	case errSecInteractionNotAllowed:
		kind = ErrLocked
	case errSecUserCanceled:
		kind = ErrCanceled
	case errSecAuthFailed:
		kind = ErrDenied
	case errSecDecode:
		kind = ErrCorrupt
	case errSecMissingEntitlement:
		kind = ErrDenied
		detail = "missing keychain entitlement"
	case errSecNotAvailable:
		kind = ErrUnavailable
	default:
		kind = ErrUnavailable
		detail = fmt.Sprintf("OSStatus %d", status)
	}
	return &Error{Kind: kind, Backend: BackendKeychain, Op: op, Detail: detail}
}

func (f *darwinFuncs) getExact(ctx context.Context, service, account string, policy InteractionPolicy) ([]byte, error) {
	if err := checkDarwinCtx(ctx, "get"); err != nil {
		return nil, err
	}
	svcRef := f.newCFString(service)
	if svcRef == 0 {
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "get", Detail: "allocate service string"}
	}
	defer f.cfRelease(svcRef)
	acctRef := f.newCFString(account)
	if acctRef == 0 {
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "get", Detail: "allocate account string"}
	}
	defer f.cfRelease(acctRef)

	authCtx := f.newAuthContext(policy)
	if authCtx == 0 {
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "get", Detail: "allocate authentication context"}
	}
	defer authCtx.Send(f.selRelease)

	keys := []uintptr{
		f.kSecClass,
		f.kSecAttrService,
		f.kSecAttrAccount,
		f.kSecAttrSynchronizable,
		f.kSecReturnData,
		f.kSecMatchLimit,
		f.kSecUseAuthenticationContext,
	}
	vals := []uintptr{
		f.kSecClassGenericPassword,
		svcRef,
		acctRef,
		f.kCFBooleanFalse,
		f.kCFBooleanTrue,
		f.kSecMatchLimitAll,
		uintptr(authCtx),
	}
	query := f.newCFDict(keys, vals)
	if query == 0 {
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "get", Detail: "allocate query dictionary"}
	}
	defer f.cfRelease(query)

	var result uintptr
	status := f.secItemCopyMatching(query, &result)
	if result != 0 {
		defer f.cfRelease(result)
	}
	if err := checkDarwinCtx(ctx, "get"); err != nil {
		return nil, err
	}
	if status != errSecSuccess {
		return nil, mapDarwinOSStatus(status, "get")
	}
	if result == 0 {
		return nil, &Error{Kind: ErrNotFound, Backend: BackendKeychain, Op: "get"}
	}

	typeID := f.cfGetTypeID(result)
	var dataRef uintptr
	switch typeID {
	case f.cfDataGetTypeID():
		dataRef = result
	case f.cfArrayGetTypeID():
		count := f.cfArrayGetCount(result)
		if count == 0 {
			return nil, &Error{Kind: ErrNotFound, Backend: BackendKeychain, Op: "get"}
		}
		if count > 1 {
			return nil, &Error{Kind: ErrConflict, Backend: BackendKeychain, Op: "get", Detail: "multiple matching keychain entries"}
		}
		elem := f.cfArrayGetValueAtIndex(result, 0)
		if elem == 0 || f.cfGetTypeID(elem) != f.cfDataGetTypeID() {
			return nil, &Error{Kind: ErrCorrupt, Backend: BackendKeychain, Op: "get", Detail: "unexpected keychain result type"}
		}
		dataRef = elem
	default:
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendKeychain, Op: "get", Detail: "unexpected keychain result type"}
	}
	out, err := f.copyCFDataBytes(dataRef)
	if err != nil {
		return nil, err
	}
	if err := ValidateSecretValue(out); err != nil {
		clear(out)
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendKeychain, Op: "get", Detail: "stored keychain value is invalid"}
	}
	return out, nil
}

func (darwinStore) Set(ctx context.Context, req SetRequest) (StoredItem, error) {
	if err := checkDarwinCtx(ctx, "set"); err != nil {
		return StoredItem{}, err
	}
	if err := req.Validate(true); err != nil {
		return StoredItem{}, err
	}
	account, err := AccountName(req.Purpose, req.Target, req.EntryID)
	if err != nil {
		return StoredItem{}, err
	}
	f, err := loadDarwinFuncs()
	if err != nil {
		return StoredItem{}, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "set", Detail: "macOS Keychain frameworks unavailable", Cause: err}
	}

	svcRef := f.newCFString(req.Purpose.ServiceName())
	if svcRef == 0 {
		return StoredItem{}, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "set", Detail: "allocate service string"}
	}
	defer f.cfRelease(svcRef)
	acctRef := f.newCFString(account)
	if acctRef == 0 {
		return StoredItem{}, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "set", Detail: "allocate account string"}
	}
	defer f.cfRelease(acctRef)

	valCopy := make([]byte, len(req.Secret))
	copy(valCopy, req.Secret)
	defer clear(valCopy)
	dataRef := f.newCFData(valCopy)
	if dataRef == 0 {
		return StoredItem{}, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "set", Detail: "allocate secret data"}
	}
	defer f.cfRelease(dataRef)

	authCtx := f.newAuthContext(req.Policy)
	if authCtx == 0 {
		return StoredItem{}, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "set", Detail: "allocate authentication context"}
	}
	defer authCtx.Send(f.selRelease)

	keys := []uintptr{
		f.kSecClass,
		f.kSecAttrService,
		f.kSecAttrAccount,
		f.kSecAttrSynchronizable,
		f.kSecValueData,
		f.kSecUseAuthenticationContext,
	}
	vals := []uintptr{
		f.kSecClassGenericPassword,
		svcRef,
		acctRef,
		f.kCFBooleanFalse,
		dataRef,
		uintptr(authCtx),
	}
	attrs := f.newCFDict(keys, vals)
	if attrs == 0 {
		return StoredItem{}, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "set", Detail: "allocate attributes dictionary"}
	}
	defer f.cfRelease(attrs)

	if err := checkDarwinCtx(ctx, "set"); err != nil {
		return StoredItem{}, err
	}
	status := f.secItemAdd(attrs, 0)
	if status != errSecSuccess {
		if ctxErr := checkDarwinCtx(ctx, "set"); ctxErr != nil {
			// A canceled native add may still have landed.
			return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendKeychain, Op: "set", Detail: "context canceled during keychain write", Cause: ctxErr}
		}
		return StoredItem{}, mapDarwinOSStatus(status, "set")
	}

	// Verify exact round-trip readback before reporting success.
	readBack, err := f.getExact(ctx, req.Purpose.ServiceName(), account, req.Policy)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return StoredItem{}, &Error{Kind: ErrReadbackMismatch, Backend: BackendKeychain, Op: "set", Detail: "keychain entry missing on readback", Cause: err}
		}
		return StoredItem{}, &Error{Kind: ErrUnknownOutcome, Backend: BackendKeychain, Op: "set", Detail: "keychain readback failed after write", Cause: err}
	}
	defer clear(readBack)
	if subtle.ConstantTimeCompare(readBack, valCopy) != 1 {
		return StoredItem{}, &Error{Kind: ErrReadbackMismatch, Backend: BackendKeychain, Op: "set", Detail: "keychain readback mismatch"}
	}
	if err := checkDarwinCtx(ctx, "set"); err != nil {
		return StoredItem{}, err
	}
	ref := Ref{Version: RefVersion, Backend: BackendKeychain, ID: req.EntryID}
	return StoredItem{Ref: &ref}, nil
}

func (darwinStore) Get(ctx context.Context, req GetRequest) ([]byte, error) {
	if err := checkDarwinCtx(ctx, "get"); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if req.Item.Ref == nil {
		return nil, &Error{Kind: ErrUnsupportedPlatform, Backend: BackendKeychain, Op: "get", Detail: "macOS Keychain requires an external reference"}
	}
	if err := req.Item.Ref.ValidateForBackend(BackendKeychain); err != nil {
		return nil, err
	}
	account, err := AccountName(req.Purpose, req.Target, req.Item.Ref.ID)
	if err != nil {
		return nil, err
	}
	f, err := loadDarwinFuncs()
	if err != nil {
		return nil, &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "get", Detail: "macOS Keychain frameworks unavailable", Cause: err}
	}
	return f.getExact(ctx, req.Purpose.ServiceName(), account, req.Policy)
}

func (darwinStore) Delete(ctx context.Context, req DeleteRequest) error {
	if err := checkDarwinCtx(ctx, "delete"); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	if err := req.Ref.ValidateForBackend(BackendKeychain); err != nil {
		return err
	}
	account, err := AccountName(req.Purpose, req.Target, req.Ref.ID)
	if err != nil {
		return err
	}
	f, err := loadDarwinFuncs()
	if err != nil {
		return &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "delete", Detail: "macOS Keychain frameworks unavailable", Cause: err}
	}

	svcRef := f.newCFString(req.Purpose.ServiceName())
	if svcRef == 0 {
		return &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "delete", Detail: "allocate service string"}
	}
	defer f.cfRelease(svcRef)
	acctRef := f.newCFString(account)
	if acctRef == 0 {
		return &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "delete", Detail: "allocate account string"}
	}
	defer f.cfRelease(acctRef)

	keys := []uintptr{
		f.kSecClass,
		f.kSecAttrService,
		f.kSecAttrAccount,
		f.kSecAttrSynchronizable,
	}
	vals := []uintptr{
		f.kSecClassGenericPassword,
		svcRef,
		acctRef,
		f.kCFBooleanFalse,
	}
	query := f.newCFDict(keys, vals)
	if query == 0 {
		return &Error{Kind: ErrUnavailable, Backend: BackendKeychain, Op: "delete", Detail: "allocate query dictionary"}
	}
	defer f.cfRelease(query)

	status := f.secItemDelete(query)
	if err := checkDarwinCtx(ctx, "delete"); err != nil {
		return err
	}
	if status == errSecItemNotFound || status == errSecSuccess {
		return nil
	}
	return mapDarwinOSStatus(status, "delete")
}

func checkDarwinCtx(ctx context.Context, op string) error {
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
	return &Error{Kind: kind, Backend: BackendKeychain, Op: op, Cause: err}
}
