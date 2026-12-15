package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func egyptRiverDailyRole(e *Engine) *storage.Role {
	r := egyptMissionRole()
	r.Set(Key(20113, 814), 1)
	r.Set(Key(2004, 2054), 1)
	r.Set(Key(3120, 4), true)
	r.Set(34113, (e.Sec()+28800)/86400-8)
	for _, row := range e.Config.Tables["StoneConfig"] {
		r.Set(Key(5113, row.N("tid")), 1)
	}
	return r
}

func TestEgyptRiverLocalRewardCaptureCooldownExpiryAndReopen(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptRiverDailyRole(e)
	if err := e.RefreshEgyptRiverGift(r); err != nil {
		t.Fatal(err)
	}
	gift, err := readPrivate[*egyptRiverGift](r, egyptRiverKey)
	if err != nil || gift == nil || gift.Item != 122002 || gift.Count <= 0 {
		t.Fatal("river failed to capture actual resource production", gift, err)
	}
	before, _ := json.Marshal(r)
	if err = e.RefreshEgyptRiverGift(r); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("refresh bypassed original cooldown")
	}
	var loaded storage.Role
	if err = json.Unmarshal(before, &loaded); err != nil {
		t.Fatal(err)
	}
	// A factory assignment change does not inflate a pending server snapshot.
	loaded.Set(Key(38113, 804), 10)
	a, err := e.ClaimEgyptRiverGift(&loaded)
	if err != nil || len(a.IDs) != 1 || a.IDs[0] != Key(13005, gift.Item) || a.Counts[0] != gift.Count {
		t.Fatal("pending river gift not preserved across reload or stats change", a, err)
	}
	a, err = e.ClaimEgyptRiverGift(&loaded)
	if err != nil || len(a.IDs) != 0 {
		t.Fatal("river replay", a, err)
	}
	*now = now.Add(20 * time.Second)
	if err = e.RefreshEgyptRiverGift(&loaded); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(20 * time.Second)
	if _, err = e.ClaimEgyptRiverGift(&loaded); !IsRefusal(err) {
		t.Fatal("expired floating gift claimed", err)
	}
	if err = e.RefreshEgyptRiverGift(&loaded); err != nil {
		t.Fatal("expired gift blocked next refresh", err)
	}
	locked := egyptTestRole()
	if err = e.RefreshEgyptRiverGift(locked); !IsRefusal(err) {
		t.Fatal("locked river refreshed", err)
	}
	empty := egyptTestRole()
	empty.Set(Key(2004, 2054), 1)
	if err = e.RefreshEgyptRiverGift(empty); !IsRefusal(err) {
		t.Fatal("zero-producing river fabricated resources", err)
	}
}

func TestEgyptDailyLocalFreeClaimsActualItemsUseAndUTC8Reset(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptRiverDailyRole(e)
	for i := 0; i < 2; i++ {
		a, err := e.ClaimEgyptDailyGift(r, false)
		if err != nil || len(a.IDs) != 1 || a.Counts[0] != 3 {
			t.Fatal("configured daily reward", a, err)
		}
	}
	for _, all := range []bool{false, true} {
		a, err := e.ClaimEgyptDailyGift(r, all)
		if err != nil || len(a.IDs) != 0 {
			t.Fatal("daily cap bypass", a, err)
		}
	}
	if Get(r, 15113) != 2 || Get(r, Key(13005, 110271)) != 6 {
		t.Fatal("daily rewards not actual inventory")
	}
	if _, err := e.UseEgyptStoneAdd(r, 110271, 6, nil, nil); err != nil {
		t.Fatal("daily acceleration reward unusable", err)
	}
	if Get(r, Key(13005, 110207)) <= 0 || Get(r, Key(13005, 110271)) != 0 {
		t.Fatal("daily award did not become actual tribute")
	}
	*now = now.Add(12 * time.Hour)
	a, err := e.ClaimEgyptDailyGift(r, true)
	if err != nil || len(a.IDs) != 1 || a.Counts[0] != 6 || Get(r, 15113) != 2 {
		t.Fatal("UTC+8 next-day batch", a, err)
	}
	r.Set(34113, (e.Sec()+28800)/86400)
	if _, err = e.ClaimEgyptDailyGift(r, true); !IsRefusal(err) {
		t.Fatal("daily batch ignored original eight-day unlock", err)
	}
	if Get(r, Key(2096, 4)) > 0 || Get(r, Key(2096, 8)) > 0 {
		t.Fatal("free claims created permanent privilege")
	}
}
