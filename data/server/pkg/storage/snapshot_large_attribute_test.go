package storage

import (
	"strconv"
	"testing"
)

func TestSnapshotOriginalStringAttributeBoundary(t *testing.T) {
	r := &Role{Attributes: map[string]any{}}
	for _, id := range []int64{10147, 999999999999999, 1000000000000000, 179233920000010147} {
		r.Set(id, true)
	}
	a, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 8 {
		t.Fatal(a)
	}
	for i := 0; i < len(a); i += 2 {
		switch id := a[i].(type) {
		case int64:
			if id >= 1000000000000000 {
				t.Fatal("large attr emitted as number", id)
			}
		case string:
			n, er := strconv.ParseInt(id, 10, 64)
			if er != nil || n < 1000000000000000 {
				t.Fatal("invalid string attribute", id)
			}
		default:
			t.Fatal("unexpected attribute type", a[i])
		}
	}
	if a[6] != "179233920000010147" {
		t.Fatal("precision lost", a[6])
	}
}
