package progression

import (
	"shiguang/pkg/storage"
	"testing"
)

func TestPublicServerMatchesLocalClientPrefix(t *testing.T) {
	local := &storage.Role{ID: 10227020654, Attributes: map[string]any{"1061": int64(1)}}
	for _, server := range []int64{1, 10227} {
		if !publicServerMatches(local, server) {
			t.Fatalf("local identity rejected: %d", server)
		}
	}
	for _, server := range []int64{0, -1, 2, 10226, 10228} {
		if publicServerMatches(local, server) {
			t.Fatalf("wrong server accepted: %d", server)
		}
	}
	foreign := &storage.Role{ID: local.ID, Attributes: map[string]any{"1061": int64(54)}}
	if !publicServerMatches(foreign, 54) || publicServerMatches(foreign, 10227) || publicServerMatches(foreign, 1) || publicServerMatches(nil, 1) {
		t.Fatal("foreign or missing role matched local alias")
	}
}
