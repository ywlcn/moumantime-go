package storage

import (
	"encoding/json"
	"testing"
)

func TestLoadLiveReturnsRememberedRoleWithoutStore(t *testing.T) {
	s := &Store{}
	role := &Role{Account: "a", Revision: 4, Records: 9, SyncedRevision: 4, SyncedSec: 9, SyncedStamp: 7, SyncValid: true, DerivedSec: 11, UnlockSyncedSec: 12, EffectMemo: map[string]any{"fx": []int{1}}}
	payload := []byte(`{"account":"a"}`)
	s.rememberLive("a", 3, payload, role)
	got, ok := s.LoadLive("a")
	if !ok || got == nil || !got.SyncValid || got.Revision != 4 || got.DerivedSec != 11 {
		t.Fatalf("load live %+v ok=%v", got, ok)
	}
	if _, ok = s.LoadLive("missing"); ok {
		t.Fatal("missing account")
	}
}

func TestLiveRoleSurvivesReloadOfTheSamePayload(t *testing.T) {
	s := &Store{}
	role := &Role{Account: "a", Revision: 4, Records: 9, SyncedRevision: 4, SyncedSec: 9, SyncedStamp: 7, SyncValid: true, DerivedSec: 11, UnlockSyncedSec: 12, EffectMemo: map[string]any{"fx": []int{1}}}
	payload := []byte(`{"account":"a"}`)
	s.rememberLive("a", 3, payload, role)
	role.EffectMemo["fx"] = []int{2}
	next := &Role{}
	s.restoreLive("a", 3, payload, next)
	if !next.SyncValid || next.Revision != 4 || next.Records != 9 || next.SyncedSec != 9 || next.SyncedStamp != 7 || next.DerivedSec != 11 || next.UnlockSyncedSec != 12 {
		t.Fatalf("flags %+v", next)
	}
	hits, _ := next.EffectMemo["fx"].([]int)
	if len(hits) != 1 || hits[0] != 1 {
		t.Fatalf("memo changed with the caller %#v", next.EffectMemo["fx"])
	}
	s.restoreLive("a", 4, payload, next)
	if next.Revision != 4 {
		t.Fatal("a different version must not replace an already restored role")
	}
	other := &Role{Revision: 1}
	s.restoreLive("a", 4, payload, other)
	if other.SyncValid || other.Revision != 1 {
		t.Fatal("version mismatch restored a role")
	}
}

func TestClonePersistedRoleMatchesJSONTypes(t *testing.T) {
	role := &Role{
		ID:      9,
		Account: "a",
		Attributes: map[string]any{
			"10": int64(3),
			"11": true,
			"12": "x",
		},
		State: map[string]int64{"k": 2},
		Data:  map[string]json.RawMessage{"b": []byte(`{"z":1}`)},
	}
	cloned := clonePersistedRole(role)
	raw, err := json.Marshal(role)
	if err != nil {
		t.Fatal(err)
	}
	role.Attributes["10"] = int64(8)
	role.Data["b"][0] = ' '
	if cloned.Attributes["10"].(float64) != 3 || cloned.Attributes["11"].(bool) != true || cloned.Attributes["12"].(string) != "x" {
		t.Fatalf("attributes %#v", cloned.Attributes)
	}
	if string(cloned.Data["b"]) != `{"z":1}` || cloned.State["k"] != 2 || cloned.ID != 9 {
		t.Fatalf("clone changed %+v", cloned)
	}
	var parsed Role
	if err = json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	again := clonePersistedRole(&parsed)
	if again.Attributes["10"].(float64) != parsed.Attributes["10"].(float64) {
		t.Fatal("float attribute drifted")
	}
}
