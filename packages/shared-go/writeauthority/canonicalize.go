package writeauthority

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CanonicalJSON returns deterministic UTF-8 JSON with sorted object keys.
// Duplicate object keys are rejected (LF-2). Trailing content after one value is rejected.
func CanonicalJSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, ErrTrailingJSON
	}
	var buf bytes.Buffer
	if err := writeCanonical(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CanonicalJSONValue canonicalizes an already-parsed value.
func CanonicalJSONValue(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeCanonical(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			return decodeObject(dec)
		case '[':
			return decodeArray(dec)
		default:
			return nil, fmt.Errorf("%w: unexpected delim %v", ErrInvalidJSON, t)
		}
	case bool, string, nil:
		return t, nil
	case json.Number:
		return t, nil
	case float64:
		return json.Number(strconv.FormatFloat(t, 'f', -1, 64)), nil
	default:
		return nil, fmt.Errorf("%w: unsupported token %T", ErrInvalidJSON, tok)
	}
}

func decodeObject(dec *json.Decoder) (map[string]any, error) {
	out := make(map[string]any)
	seen := make(map[string]struct{})
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("%w: object key must be string", ErrInvalidJSON)
		}
		if !utf8.ValidString(key) {
			return nil, fmt.Errorf("%w: invalid utf8 key", ErrInvalidJSON)
		}
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateJSONKey, key)
		}
		seen[key] = struct{}{}
		val, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		out[key] = val
	}
	end, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	if end != json.Delim('}') {
		return nil, fmt.Errorf("%w: expected object end", ErrInvalidJSON)
	}
	return out, nil
}

func decodeArray(dec *json.Decoder) ([]any, error) {
	out := make([]any, 0)
	for dec.More() {
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	end, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	if end != json.Delim(']') {
		return nil, fmt.Errorf("%w: expected array end", ErrInvalidJSON)
	}
	return out, nil
}

func writeCanonical(buf *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if t {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		buf.Write(b)
	case json.Number:
		s := string(t)
		if s == "" {
			return fmt.Errorf("%w: empty number", ErrInvalidJSON)
		}
		buf.WriteString(s)
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			kb, err := json.Marshal(k)
			if err != nil {
				return err
			}
			buf.Write(kb)
			buf.WriteByte(':')
			if err := writeCanonical(buf, t[k]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	case []any:
		buf.WriteByte('[')
		for i, el := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeCanonical(buf, el); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	default:
		return fmt.Errorf("%w: unsupported type %T", ErrInvalidJSON, v)
	}
	return nil
}

// NormalizePath keeps the concrete path with resource IDs; rejects empty path.
// It does not decode %2F into path separators (avoids double-encoding confusion).
func NormalizePath(path string) (string, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidClaims)
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	// Collapse only duplicate slashes that are not part of encoding.
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	return p, nil
}
