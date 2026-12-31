//go:build windows

package secret

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// maxDPAPIBlobBytes bounds encrypted/decrypted DPAPI payloads.
	// MaxSecretBytes (8192) plus envelope header/target overhead fits with headroom.
	maxDPAPIBlobBytes = 20480

	// maxDPAPIBase64Len bounds Base64-encoded DPAPI blobs stored in config.json.
	maxDPAPIBase64Len = 28000

	aiEnvelopeVersion uint8 = 1
)

// aiEnvelopeMagic distinguishes PurposeAIKey DPAPI payloads from raw legacy
// GitHub PAT payloads. NUL cannot appear in valid secret values.
var aiEnvelopeMagic = []byte("JJGO_AI_KEY_ENV\x00")

type windowsStore struct{}

// NewPlatformStore returns the current-user Windows DPAPI credential store.
func NewPlatformStore() Store {
	return windowsStore{}
}

// IsAIEnvelope reports whether raw starts with the structured Windows DPAPI AI
// credential envelope header and therefore must not be treated as a legacy GitHub PAT.
func IsAIEnvelope(raw []byte) bool {
	return bytes.HasPrefix(raw, aiEnvelopeMagic)
}

// ProtectDPAPI encrypts data with Windows DPAPI scoped strictly to the current
// user and with UI prompts forbidden. It never sets CRYPTPROTECT_LOCAL_MACHINE.
func ProtectDPAPI(data []byte) ([]byte, error) {
	return runDPAPI(data, true)
}

// UnprotectDPAPI decrypts data previously protected by current-user DPAPI with
// UI prompts forbidden.
func UnprotectDPAPI(data []byte) ([]byte, error) {
	return runDPAPI(data, false)
}

func runDPAPI(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 || len(data) > maxDPAPIBlobBytes {
		return nil, &Error{
			Kind:    ErrInvalidInput,
			Backend: BackendDPAPI,
			Op:      dpapiOpName(encrypt),
			Detail:  "credential blob size out of bounds",
		}
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		kind := ErrCorrupt
		if encrypt {
			kind = ErrUnavailable
		}
		return nil, &Error{
			Kind:    kind,
			Backend: BackendDPAPI,
			Op:      dpapiOpName(encrypt),
			Detail:  "Windows DPAPI could not process credential",
		}
	}
	if out.Data == nil || out.Size == 0 {
		return nil, &Error{
			Kind:    ErrCorrupt,
			Backend: BackendDPAPI,
			Op:      dpapiOpName(encrypt),
			Detail:  "Windows DPAPI returned empty data",
		}
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	if int(out.Size) > maxDPAPIBlobBytes {
		raw := unsafe.Slice(out.Data, out.Size)
		clear(raw)
		return nil, &Error{
			Kind:    ErrCorrupt,
			Backend: BackendDPAPI,
			Op:      dpapiOpName(encrypt),
			Detail:  "Windows DPAPI output exceeds size limit",
		}
	}
	raw := unsafe.Slice(out.Data, out.Size)
	defer clear(raw)
	return append([]byte(nil), raw...), nil
}

func dpapiOpName(encrypt bool) string {
	if encrypt {
		return "protect"
	}
	return "unprotect"
}

func (windowsStore) Available(ctx context.Context, _ InteractionPolicy) Availability {
	if ctx != nil && ctx.Err() != nil {
		return Availability{
			Status:  StatusUnknown,
			Backend: BackendDPAPI,
			UsesRef: false,
			Reason:  "availability check canceled",
		}
	}
	return Availability{
		Status:  StatusAvailable,
		Backend: BackendDPAPI,
		UsesRef: false,
	}
}

func (windowsStore) Set(ctx context.Context, req SetRequest) (StoredItem, error) {
	if err := checkContext(ctx, BackendDPAPI, "set"); err != nil {
		return StoredItem{}, err
	}
	if err := req.Validate(false); err != nil {
		return StoredItem{}, err
	}
	var payload []byte
	switch req.Purpose {
	case PurposeGitHubPAT:
		// Keep legacy raw DPAPI format so existing github.Seal / github.Unseal stay bidirectionally compatible.
		payload = bytes.Clone(req.Secret)
	case PurposeAIKey:
		var err error
		payload, err = encodeAIEnvelope(req.Purpose, req.Target, req.Secret)
		if err != nil {
			return StoredItem{}, err
		}
	default:
		return StoredItem{}, &Error{Kind: ErrInvalidInput, Backend: BackendDPAPI, Op: "set", Detail: "unknown credential purpose"}
	}
	defer clear(payload)

	cipher, err := ProtectDPAPI(payload)
	if err != nil {
		return StoredItem{}, err
	}
	if err := checkContext(ctx, BackendDPAPI, "set"); err != nil {
		return StoredItem{}, err
	}

	// Read back and verify in constant time before returning ciphertext.
	roundTrip, err := UnprotectDPAPI(cipher)
	if err != nil {
		return StoredItem{}, &Error{Kind: ErrReadbackMismatch, Backend: BackendDPAPI, Op: "set", Detail: "failed to verify encrypted payload", Cause: err}
	}
	defer clear(roundTrip)
	if subtle.ConstantTimeCompare(roundTrip, payload) != 1 {
		return StoredItem{}, &Error{Kind: ErrReadbackMismatch, Backend: BackendDPAPI, Op: "set", Detail: "encrypted payload readback mismatch"}
	}
	if err := checkContext(ctx, BackendDPAPI, "set"); err != nil {
		return StoredItem{}, err
	}
	return StoredItem{Ciphertext: base64.StdEncoding.EncodeToString(cipher)}, nil
}

func (windowsStore) Get(ctx context.Context, req GetRequest) ([]byte, error) {
	if err := checkContext(ctx, BackendDPAPI, "get"); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if req.Item.Ref != nil {
		return nil, &Error{
			Kind:    ErrUnsupportedPlatform,
			Backend: BackendDPAPI,
			Op:      "get",
			Detail:  "external credential references are not supported on Windows DPAPI",
		}
	}
	if len(req.Item.Ciphertext) > maxDPAPIBase64Len {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "ciphertext exceeds size limit"}
	}
	cipher, err := base64.StdEncoding.DecodeString(req.Item.Ciphertext)
	if err != nil || len(cipher) == 0 {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "ciphertext is not valid Base64"}
	}
	if len(cipher) > maxDPAPIBlobBytes {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "decoded ciphertext exceeds size limit"}
	}
	plain, err := UnprotectDPAPI(cipher)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	if err := checkContext(ctx, BackendDPAPI, "get"); err != nil {
		return nil, err
	}

	switch req.Purpose {
	case PurposeGitHubPAT:
		if IsAIEnvelope(plain) {
			return nil, &Error{Kind: ErrTargetMismatch, Backend: BackendDPAPI, Op: "get", Detail: "AI credential envelope rejected for GitHub PAT"}
		}
		if err := ValidateSecretValue(plain); err != nil {
			return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "decrypted GitHub PAT is invalid"}
		}
		return bytes.Clone(plain), nil
	case PurposeAIKey:
		secretVal, err := decodeAIEnvelope(plain, req.Purpose, req.Target)
		if err != nil {
			return nil, err
		}
		return secretVal, nil
	default:
		return nil, &Error{Kind: ErrInvalidInput, Backend: BackendDPAPI, Op: "get", Detail: "unknown credential purpose"}
	}
}

func (windowsStore) Delete(context.Context, DeleteRequest) error {
	return &Error{
		Kind:    ErrUnsupportedPlatform,
		Backend: BackendDPAPI,
		Op:      "delete",
		Detail:  "Windows DPAPI clears ciphertext from configuration",
	}
}

// encodeAIEnvelope builds:
// [16-byte magic][1-byte version][2-byte purpose len][purpose][2-byte target len][target][4-byte secret len][secret]
func encodeAIEnvelope(purpose Purpose, target string, secretVal []byte) ([]byte, error) {
	p := purpose.ServiceName()
	if len(p) > 0xffff || len(target) > 0xffff || len(secretVal) > MaxSecretBytes {
		return nil, &Error{Kind: ErrInvalidInput, Backend: BackendDPAPI, Op: "encode_envelope", Detail: "envelope field exceeds limit"}
	}
	total := len(aiEnvelopeMagic) + 1 + 2 + len(p) + 2 + len(target) + 4 + len(secretVal)
	buf := make([]byte, total)
	off := copy(buf, aiEnvelopeMagic)
	buf[off] = aiEnvelopeVersion
	off++
	binary.BigEndian.PutUint16(buf[off:off+2], uint16(len(p)))
	off += 2
	off += copy(buf[off:], p)
	binary.BigEndian.PutUint16(buf[off:off+2], uint16(len(target)))
	off += 2
	off += copy(buf[off:], target)
	binary.BigEndian.PutUint32(buf[off:off+4], uint32(len(secretVal)))
	off += 4
	copy(buf[off:], secretVal)
	return buf, nil
}

func decodeAIEnvelope(raw []byte, wantPurpose Purpose, wantTarget string) ([]byte, error) {
	if !bytes.HasPrefix(raw, aiEnvelopeMagic) || len(raw) < len(aiEnvelopeMagic)+1 {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "invalid AI credential envelope"}
	}
	off := len(aiEnvelopeMagic)
	ver := raw[off]
	off++
	if ver != aiEnvelopeVersion {
		return nil, &Error{Kind: ErrVersionMismatch, Backend: BackendDPAPI, Op: "get", Detail: "unsupported AI credential envelope version"}
	}
	if len(raw)-off < 2 {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "truncated AI credential envelope"}
	}
	pLen := int(binary.BigEndian.Uint16(raw[off : off+2]))
	off += 2
	if len(raw)-off < pLen+2 {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "truncated AI credential envelope"}
	}
	gotPurpose := raw[off : off+pLen]
	off += pLen
	tLen := int(binary.BigEndian.Uint16(raw[off : off+2]))
	off += 2
	if len(raw)-off < tLen+4 {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "truncated AI credential envelope"}
	}
	gotTarget := raw[off : off+tLen]
	off += tLen
	sLen := int(binary.BigEndian.Uint32(raw[off : off+4]))
	off += 4
	if sLen <= 0 || sLen > MaxSecretBytes || len(raw)-off != sLen {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "invalid AI credential envelope length"}
	}
	if subtle.ConstantTimeCompare(gotPurpose, []byte(wantPurpose.ServiceName())) != 1 {
		return nil, &Error{Kind: ErrTargetMismatch, Backend: BackendDPAPI, Op: "get", Detail: "AI credential purpose mismatch"}
	}
	if subtle.ConstantTimeCompare(gotTarget, []byte(wantTarget)) != 1 {
		return nil, &Error{Kind: ErrTargetMismatch, Backend: BackendDPAPI, Op: "get", Detail: "AI credential target mismatch"}
	}
	secretVal := raw[off : off+sLen]
	if err := ValidateSecretValue(secretVal); err != nil {
		return nil, &Error{Kind: ErrCorrupt, Backend: BackendDPAPI, Op: "get", Detail: "decrypted AI credential is invalid"}
	}
	return bytes.Clone(secretVal), nil
}

func checkContext(ctx context.Context, backend Backend, op string) error {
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
	return &Error{Kind: kind, Backend: backend, Op: op, Cause: err}
}
