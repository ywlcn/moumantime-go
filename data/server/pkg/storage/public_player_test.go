package storage

import (
	"encoding/json"
	"os"
	"testing"
)

func TestPublicPlayerRole(t *testing.T) {
	if PublicPlayerRole(&Role{ID: 13739192147, Account: "acc:real"}) != true {
		t.Fatal("real player")
	}
	for _, r := range []*Role{
		{ID: 10233731851, Account: "major-entry-test-x"},
		{ID: 39001, Account: "wonder-realtime-x"},
		{ID: 99421756111, Account: "major-helper-x"},
		{ID: 13739192147, Account: "boss-a"},
		nil,
	} {
		if PublicPlayerRole(r) {
			t.Fatalf("accepted %v", r)
		}
	}
}

func TestNumericRankLeaderSkipsPlaceholderAccounts(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	rows := []*Role{
		{ID: 10233731851, Account: "major-entry-test-x", Attributes: map[string]any{"24001": int64(9007199254740993)}},
		{ID: 39001, Account: "wonder-realtime-x", Attributes: map[string]any{"24001": int64(36210900)}},
		{ID: 99421756111, Account: "major-helper-x", Attributes: map[string]any{"24001": int64(100000)}},
		{ID: 13739192147, Account: "acc:real", Attributes: map[string]any{"24001": int64(341024881068)}},
	}
	for _, r := range rows {
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(s.file(r.Account), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	spec := RankFactDefinition{ID: 102, Attribute: 24001, Minimum: 1}
	got, err := s.NumericRankLeader(spec, 0)
	if err != nil || len(got) != 1 || got[0].ID != 13739192147 || got[0].Account != "acc:real" {
		t.Fatalf("leader %#v %v", got, err)
	}
}
