package storage

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestRocketPioneersBoundedFreshAndTieOrder(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := int64(1); i <= 40; i++ {
		a := fmt.Sprint("rocket-top-", i)
		server := int64(1)
		if i == 40 {
			server = 2
		}
		b, _ := json.Marshal(map[string]int64{"Period": 100, "Score": 10})
		var unlocked any = 1
		if i%2 != 0 {
			unlocked = true // Older roles use a JSON boolean for this unlock.
		}
		_, err = s.LoadOrCreate(a, func() *Role {
			return &Role{ID: i, Account: a, Attributes: map[string]any{"1061": server, "803402004": unlocked}, Data: map[string]json.RawMessage{"rocket-qualification:v1": b}}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.DisplayRankingRoles(); err != nil {
		t.Fatal(err)
	}
	_, err = s.Transaction("rocket-top-39", func() *Role { return nil }, func(r *Role) error {
		r.Data["rocket-qualification:v1"] = json.RawMessage(`{"Period":100,"Score":99}`)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.RocketPioneers(1, 100)
	if err != nil || len(rows) != 30 {
		t.Fatalf("len=%d err=%v", len(rows), err)
	}
	if rows[0].ID != 39 || rows[1].ID != 1 || rows[29].ID != 29 {
		t.Fatal("fresh/tie order incorrect", rows[0].ID, rows[1].ID, rows[29].ID)
	}
	identities, err := s.ServerRoleIdentities(2)
	if err != nil || len(identities) != 1 || identities[0].ID != 40 || len(identities[0].Data) != 0 {
		t.Fatal("server scope/identity projection", identities, err)
	}
}

func TestSageRankingParticipantsScopeAndProjection(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := int64(1); i <= 3; i++ {
		a := fmt.Sprint("sage-scope-", i)
		server := int64(1)
		if i == 3 {
			server = 2
		}
		data := map[string]json.RawMessage{}
		if i != 2 {
			data["sage:titles"] = json.RawMessage(`{"Titles":{}}`)
		}
		_, err = s.LoadOrCreate(a, func() *Role {
			return &Role{ID: i, Account: a, Attributes: map[string]any{"1061": server, "62099": 99}, Data: data}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.SageRankingParticipants(1, RankingProjection{Attributes: []string{"62099"}, Data: []string{"sage:titles"}})
	if err != nil || len(rows) != 1 || rows[0].ID != 1 || len(rows[0].Attributes) != 1 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}
