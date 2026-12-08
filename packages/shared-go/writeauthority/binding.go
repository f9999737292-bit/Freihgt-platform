package writeauthority

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// RequestBinding is the canonical request identity bound into a grant.
type RequestBinding struct {
	Method             string
	ConcretePath       string
	IdempotencyKey     string
	CanonicalBodyJSON  []byte // already canonical; may be empty object "{}"
	ContentSHA256      string // optional; required for file byte ops
	ByteSize           *int64
	UploadIntentID     string
	MIMEType           string
}

// Hash returns lowercase hex SHA-256 of the R1 preimage.
// Fields are newline-joined in fixed order. Optional file fields are always
// present as dedicated lines (empty when unused) to keep preimage unambiguous.
func (b RequestBinding) Hash() (string, error) {
	method := strings.ToUpper(strings.TrimSpace(b.Method))
	if method == "" {
		return "", fmt.Errorf("%w: method required", ErrInvalidClaims)
	}
	path, err := NormalizePath(b.ConcretePath)
	if err != nil {
		return "", err
	}
	body := b.CanonicalBodyJSON
	if len(body) == 0 {
		body = []byte("{}")
	}
	// Ensure body is canonical / reject duplicates if raw map marshaled elsewhere.
	canonBody, err := CanonicalJSON(body)
	if err != nil {
		return "", err
	}

	var sizeStr string
	if b.ByteSize != nil {
		sizeStr = fmt.Sprintf("%d", *b.ByteSize)
	}

	preimage := strings.Join([]string{
		method,
		path,
		b.IdempotencyKey,
		string(canonBody),
		strings.ToLower(strings.TrimSpace(b.ContentSHA256)),
		sizeStr,
		strings.TrimSpace(b.UploadIntentID),
		strings.TrimSpace(b.MIMEType),
	}, "\n")

	sum := sha256.Sum256([]byte(preimage))
	return hex.EncodeToString(sum[:]), nil
}

// HashRawBody canonicalizes raw JSON body bytes then hashes the binding.
func HashRawBody(method, path, idempotencyKey string, rawBody []byte, contentSHA256 string, byteSize *int64, uploadIntentID, mimeType string) (string, error) {
	if len(rawBody) == 0 {
		rawBody = []byte("{}")
	}
	canon, err := CanonicalJSON(rawBody)
	if err != nil {
		return "", err
	}
	return (RequestBinding{
		Method:            method,
		ConcretePath:      path,
		IdempotencyKey:    idempotencyKey,
		CanonicalBodyJSON: canon,
		ContentSHA256:     contentSHA256,
		ByteSize:          byteSize,
		UploadIntentID:    uploadIntentID,
		MIMEType:          mimeType,
	}).Hash()
}

// VerifyContentChecksum ensures actual bytes match the declared sha256 hex.
func VerifyContentChecksum(actual []byte, expectedHex string) error {
	sum := sha256.Sum256(actual)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, strings.TrimSpace(expectedHex)) {
		return fmt.Errorf("%w: content checksum", ErrRequestBindingMismatch)
	}
	return nil
}
