package gameplay

import (
	"bytes"
	"encoding/json"
	"shiguang/pkg/storage"
)

func readPrivate[T any](r *storage.Role, key string) (T, error) {
	var out T
	b := r.Data[key]
	if len(b) == 0 {
		return out, nil
	}
	err := json.Unmarshal(b, &out)
	return out, err
}
func writePrivate(r *storage.Role, key string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(b) > 2<<20 {
		return Deny("role record exceeds limit")
	}
	if r.Data == nil {
		r.Data = map[string]json.RawMessage{}
	}
	if bytes.Equal(r.Data[key], b) {
		return nil
	}
	r.Data[key] = b
	r.Records++
	return nil
}
