package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestWithYouRankIncludesOwnPair(t *testing.T) {
	e, w, a, b := withYouFixture(t)
	makeRole := func(id, server int64) *storage.Role {
		r := &storage.Role{ID: id, Attributes: map[string]any{}}
		r.Set(Key(2004, 5026), 1)
		r.Set(1061, server)
		return r
	}
	c, otherServer := makeRole(43, 1), makeRole(44, 2)
	call := func(r, partner *storage.Role, op string, args gameconfig.Row) any {
		t.Helper()
		v, err := e.WithYou(w, r, partner, op, args)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return v
	}
	for _, r := range []*storage.Role{a, b, c, otherServer} {
		call(r, nil, "firstEnter", nil)
	}
	call(a, nil, "invite", gameconfig.Row{"invitee": b.ID})
	call(b, a, "accept", gameconfig.Row{"inviter": a.ID})
	for i := 0; i < 10; i++ {
		call(a, b, "go", gameconfig.Row{"ten": false})
	}
	rows := func(r *storage.Role, single bool, size int64) []any {
		var partner *storage.Role
		if r == a {
			partner = b
		} else if r == b {
			partner = a
		}
		return call(r, partner, "suggest", gameconfig.Row{"singledog": single, "size": size}).(map[string]any)["members"].([]any)
	}
	fixtures := map[string]any{}
	for _, r := range []*storage.Role{a, b, c} {
		list := rows(r, false, 40)
		if len(list) != 2 {
			t.Fatalf("viewer %d: expected one pair and one single, got %v", r.ID, list)
		}
		pair, single := list[0].(map[string]any), list[1].(map[string]any)
		if pair["playerId"] != a.ID || pair["lover"] != b.ID || pair["total"] != int64(100) || single["playerId"] != c.ID {
			t.Fatalf("viewer %d: wrong rank order or pair: %v", r.ID, list)
		}
		if len(rows(r, false, 1)) != 1 {
			t.Fatal("rank size limit ignored")
		}
		fixtures[r.Account] = list
	}
	if list := rows(a, true, 40); len(list) != 1 || list[0].(map[string]any)["playerId"] != c.ID {
		t.Fatalf("recommendations must exclude self, pairs and other servers: %v", list)
	}
	if list := rows(c, true, 40); len(list) != 0 {
		t.Fatalf("single viewer recommended itself: %v", list)
	}
	if list := rows(otherServer, false, 40); len(list) != 1 || list[0].(map[string]any)["playerId"] != otherServer.ID {
		t.Fatalf("cross-server rank leak: %v", list)
	}
	if path := os.Getenv("WITHYOU_RANK_WIRE_OUT"); path != "" {
		data, err := json.Marshal(fixtures)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
