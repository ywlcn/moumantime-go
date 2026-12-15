package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode"
)

// equalJSONState ignores object-key order and whitespace, including RawMessage
// objects reordered by native MySQL JSON. UseNumber preserves exact integers;
// different number spellings remain different (a conservative extra write).
func equalJSONState(before, after []byte) (bool, error) {
	if bytes.Equal(before, after) {
		return true, nil
	}
	// Oversized roles retain the ordinary write path. Canonicalization is only
	// an optional write-saving optimization, never required for correctness.
	const maxCanonicalBytes = 2 << 20
	if len(before) > maxCanonicalBytes || len(after) > maxCanonicalBytes {
		return false, nil
	}
	canonical := func(raw []byte) ([]byte, error) {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			if err == nil {
				return nil, errors.New("multiple JSON values")
			}
			return nil, err
		}
		if ambiguousJSONFields(value) {
			return nil, nil
		}
		return json.Marshal(value)
	}
	a, err := canonical(before)
	if err != nil {
		return false, err
	}
	b, err := canonical(after)
	if err != nil {
		return false, err
	}
	if a == nil || b == nil {
		return false, nil
	}
	return bytes.Equal(a, b), nil
}

// Go struct decoding accepts case-insensitive field names. Reordering objects
// containing both "Score" and "score" can therefore change the consumed value;
// retain a write for these ambiguous objects instead of claiming equivalence.
func ambiguousJSONFields(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		seen := map[string]bool{}
		for key, child := range v {
			var folded strings.Builder
			for _, r := range key {
				minimum := r
				for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
					if next < minimum {
						minimum = next
					}
				}
				folded.WriteRune(minimum)
			}
			name := folded.String()
			if seen[name] || ambiguousJSONFields(child) {
				return true
			}
			seen[name] = true
		}
	case []any:
		for _, child := range v {
			if ambiguousJSONFields(child) {
				return true
			}
		}
	}
	return false
}
