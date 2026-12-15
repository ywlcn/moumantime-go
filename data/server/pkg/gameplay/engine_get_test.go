package gameplay

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"

	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Retain the exact pre-optimization implementation for paired measurements and
// compatibility checks, without changing the common conversion semantics.
func legacyGet(r *storage.Role, id int64) int64 {
	v := r.Attributes[strconv.FormatInt(id, 10)]
	if b, ok := v.(bool); ok {
		if b {
			return 1
		}
		return 0
	}
	return gameconfig.Number(v)
}

func TestGetIntegerKeyCompatibility(t *testing.T) {
	ids := []int64{math.MinInt64, math.MinInt64 + 1, -1000000000000001, -100, -1, 0, 1, 99, 100, 1061, 1000000000000001, math.MaxInt64 - 1, math.MaxInt64}
	values := []any{nil, true, false, int(37), int8(-3), int16(6), int32(-8), int64(math.MinInt64), uint(7), uint8(8), uint16(9), uint32(10), uint64(math.MaxUint64), float32(1.5), float64(-2.5), json.Number("123"), json.Number("-9223372036854775808"), json.Number("invalid"), "45", "bad", []any{1}}
	for _, id := range ids {
		for _, v := range values {
			r := &storage.Role{Attributes: map[string]any{strconv.FormatInt(id, 10): v}}
			if got, want := Get(r, id), legacyGet(r, id); got != want {
				t.Fatalf("id=%d type=%T got=%d want=%d", id, v, got, want)
			}
		}
		if got := Get(&storage.Role{}, id); got != 0 {
			t.Fatalf("nil map id=%d got=%d", id, got)
		}
		if got := Get(&storage.Role{Attributes: map[string]any{}}, id); got != 0 {
			t.Fatalf("missing id=%d got=%d", id, got)
		}
	}
	r := &storage.Role{Attributes: map[string]any{strconv.FormatInt(math.MinInt64, 10): int64(1)}}
	if n := testing.AllocsPerRun(1000, func() { getBenchmarkSink = Get(r, math.MinInt64) }); n != 0 {
		t.Fatalf("key lookup allocates %g", n)
	}
}

var getBenchmarkSink int64

func BenchmarkGetIntegerKey(b *testing.B) {
	for _, tc := range []struct {
		name string
		ids  []int64
	}{
		{"attribute", []int64{1052, 1061, 1049, 5001, 1000010131, 8001002004}},
		{"boundary", []int64{math.MinInt64, math.MaxInt64, -1, 0, 1, 99}},
	} {
		r := &storage.Role{Attributes: map[string]any{}}
		for _, id := range tc.ids {
			r.Attributes[strconv.FormatInt(id, 10)] = int64(42)
		}
		for _, impl := range []struct {
			name string
			get  func(*storage.Role, int64) int64
		}{{"legacy", legacyGet}, {"stack", Get}} {
			b.Run(tc.name+"/"+impl.name, func(b *testing.B) {
				b.ReportAllocs()
				var sum int64
				for i := 0; i < b.N; i++ {
					sum += impl.get(r, tc.ids[i%len(tc.ids)])
				}
				getBenchmarkSink = sum
			})
		}
	}
}
