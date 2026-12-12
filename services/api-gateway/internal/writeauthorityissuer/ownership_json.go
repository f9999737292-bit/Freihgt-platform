package writeauthorityissuer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// decodeOwnershipResponseStrict rejects duplicate keys, case-variant key collisions,
// trailing JSON, and malformed payloads before semantic validation.
func decodeOwnershipResponseStrict(raw []byte) (documentOwnershipResponse, error) {
	if len(raw) == 0 {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if len(raw) > maxDocumentAuthBody {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}

	exactSeen := make(map[string]struct{})
	foldSeen := make(map[string]struct{})
	fields := make(map[string]any)

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
		}
		key, ok := keyTok.(string)
		if !ok || !utf8.ValidString(key) {
			return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
		}
		if _, dup := exactSeen[key]; dup {
			return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
		}
		exactSeen[key] = struct{}{}
		folded := strings.ToLower(key)
		if _, dup := foldSeen[folded]; dup {
			// Case-variant or exact collision yields ambiguous encoding/json field mapping.
			return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
		}
		foldSeen[folded] = struct{}{}

		val, err := decodeOwnershipJSONValue(dec)
		if err != nil {
			return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
		}
		fields[folded] = val
	}
	end, err := dec.Token()
	if err != nil {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if end != json.Delim('}') {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if _, err := dec.Token(); err != io.EOF {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}

	out, err := mapOwnershipFields(fields)
	if err != nil {
		return documentOwnershipResponse{}, err
	}
	return out, nil
}

func decodeOwnershipJSONValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			return decodeOwnershipJSONObject(dec)
		case '[':
			return decodeOwnershipJSONArray(dec)
		default:
			return nil, fmt.Errorf("unexpected delim")
		}
	case bool, string, nil:
		return t, nil
	case json.Number:
		return t, nil
	case float64:
		return json.Number(strconv.FormatFloat(t, 'f', -1, 64)), nil
	default:
		return nil, fmt.Errorf("unsupported token")
	}
}

func decodeOwnershipJSONObject(dec *json.Decoder) (map[string]any, error) {
	out := make(map[string]any)
	exactSeen := make(map[string]struct{})
	foldSeen := make(map[string]struct{})
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok || !utf8.ValidString(key) {
			return nil, fmt.Errorf("bad key")
		}
		if _, dup := exactSeen[key]; dup {
			return nil, fmt.Errorf("duplicate key")
		}
		exactSeen[key] = struct{}{}
		folded := strings.ToLower(key)
		if _, dup := foldSeen[folded]; dup {
			return nil, fmt.Errorf("case-variant key")
		}
		foldSeen[folded] = struct{}{}
		val, err := decodeOwnershipJSONValue(dec)
		if err != nil {
			return nil, err
		}
		out[folded] = val
	}
	end, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if end != json.Delim('}') {
		return nil, fmt.Errorf("expected object end")
	}
	return out, nil
}

func decodeOwnershipJSONArray(dec *json.Decoder) ([]any, error) {
	out := make([]any, 0)
	for dec.More() {
		v, err := decodeOwnershipJSONValue(dec)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	end, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if end != json.Delim(']') {
		return nil, fmt.Errorf("expected array end")
	}
	return out, nil
}

func mapOwnershipFields(fields map[string]any) (documentOwnershipResponse, error) {
	var out documentOwnershipResponse
	var ok bool
	if out.Authority, ok = ownershipStringField(fields, "authority"); !ok {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if out.DocumentID, ok = ownershipStringField(fields, "document_id"); !ok {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if out.TenantID, ok = ownershipStringField(fields, "tenant_id"); !ok {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if out.OwnerCompanyID, ok = ownershipStringField(fields, "owner_company_id"); !ok {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if out.DocumentStatus, ok = ownershipStringField(fields, "document_status"); !ok {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if out.Operation, ok = ownershipStringField(fields, "operation"); !ok {
		return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
	}
	if v, exists := fields["document_version"]; exists {
		n, err := ownershipIntField(v)
		if err != nil {
			return documentOwnershipResponse{}, ErrDocumentResourceAuthorityUnavailable
		}
		out.DocumentVersion = n
	}
	if s, ok := ownershipOptionalString(fields, "related_entity_type"); ok {
		out.RelatedEntityType = s
	}
	if s, ok := ownershipOptionalString(fields, "related_entity_id"); ok {
		out.RelatedEntityID = s
	}
	if s, ok := ownershipOptionalString(fields, "shipment_id"); ok {
		out.ShipmentID = s
	}
	if s, ok := ownershipOptionalString(fields, "attachment_id"); ok {
		out.AttachmentID = s
	}
	if s, ok := ownershipOptionalString(fields, "attachment_status"); ok {
		out.AttachmentStatus = s
	}
	return out, nil
}

func ownershipStringField(fields map[string]any, key string) (string, bool) {
	v, ok := fields[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func ownershipOptionalString(fields map[string]any, key string) (string, bool) {
	v, ok := fields[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func ownershipIntField(v any) (int, error) {
	switch n := v.(type) {
	case json.Number:
		i64, err := n.Int64()
		if err != nil {
			return 0, err
		}
		return int(i64), nil
	case float64:
		return int(n), nil
	default:
		return 0, fmt.Errorf("not a number")
	}
}
