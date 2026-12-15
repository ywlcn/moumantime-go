package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestDecorationUnlockOriginalTokensAndExpiry(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(2000000000, 0) }}
	for _, tc := range []struct {
		table, op string
		expiry    int64
	}{
		{"LeaderBorder", "unlockBorder", 22003}, {"LeaderBubble", "unlockBubble", 23003}, {"LeaderBadge", "unlockBadge", 29003},
	} {
		for _, row := range cfg.Tables[tc.table] {
			id := row.N("tid")
			r := &storage.Role{Attributes: map[string]any{}}
			if !IsRefusal(e.UnlockDecoration(r, tc.op, id)) || len(r.Attributes) != 0 {
				t.Fatal("empty inventory", tc.table, id)
			}
			for _, v := range row.A("item") {
				r.Set(Key(13005, gameconfig.Number(v)), 3)
			}
			if len(row.A("skills")) != 0 {
				continue
			} // Covered with their battle effects below.
			if row.N("need") != 0 {
				if !IsRefusal(e.UnlockDecoration(r, tc.op, id)) {
					t.Fatal("unsupported unlock", tc.table, id)
				}
				continue
			}
			token := gameconfig.Number(row.A("item")[0])
			duration := cfg.Get("Item", token).N("duration_time")
			want := int64(-1)
			if duration > 0 {
				want = e.Sec() + duration
			}
			if err := e.UnlockDecoration(r, tc.op, id); err != nil {
				t.Fatal(tc.table, id, err)
			}
			if Get(r, Key(tc.expiry, id)) != want || Get(r, Key(13005, token)) != 2 {
				t.Fatal("first token", tc.table, id)
			}
			if err := e.UnlockDecoration(r, tc.op, id); err != nil {
				t.Fatal(err)
			}
			if duration == 0 {
				if Get(r, Key(13005, token)) != 2 {
					t.Fatal("permanent duplicate charged")
				}
			} else {
				if Get(r, Key(tc.expiry, id)) != want+duration || Get(r, Key(13005, token)) != 1 {
					t.Fatal("renewal")
				}
				r.Set(Key(tc.expiry, id), 9007199254740991)
				if !IsRefusal(e.UnlockDecoration(r, tc.op, id)) || Get(r, Key(13005, token)) != 1 {
					t.Fatal("overflow charged")
				}
				r.Set(Key(tc.expiry, id), e.Sec()-10)
				if err := e.UnlockDecoration(r, tc.op, id); err != nil || Get(r, Key(tc.expiry, id)) != want {
					t.Fatal("expired renewal", err)
				}
			}
		}
	}
}

func TestPetWishOriginalPoolAndPreservedProgress(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	eligible := 0
	for _, pet := range cfg.Tables["Pet"] {
		r := &storage.Role{Attributes: map[string]any{}}
		id := pet.N("tid")
		if !IsRefusal(e.SetPetWish(r, id)) {
			t.Fatal("locked module")
		}
		r.Set(Key(2004, 970), 1)
		r.Set(6071, 7)
		err := e.SetPetWish(r, id)
		if pet.B("pool_ban") || pet.N("quality") != cfg.Constants.N("PET_WISH_QUALITY") {
			if !IsRefusal(err) || Get(r, 5071) != 0 {
				t.Fatal("invalid wish accepted", id)
			}
			continue
		}
		eligible++
		if err != nil || Get(r, 5071) != id || Get(r, 6071) != 7 || Get(r, Key(1071, id)) != 0 {
			t.Fatal("wish state", id, err)
		}
		before := map[string]any{}
		for k, v := range r.Attributes {
			before[k] = v
		}
		if e.SetPetWish(r, id) != nil || !reflect.DeepEqual(before, r.Attributes) {
			t.Fatal("wish repeat")
		}
	}
	if eligible == 0 {
		t.Fatal("wish pool missing")
	}
}

func TestUpgradeableBordersAllLevelsAndBattleEffect(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, row := range cfg.Tables["LeaderBorder"] {
		if len(row.A("skills")) == 0 {
			continue
		}
		id, token := row.N("tid"), gameconfig.Number(row.A("item")[0])
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(Key(13005, token), 26)
		r.Set(Key(2022, 102001), 100)
		base, err := e.combatGiant(r, 102001, 1)
		if err != nil {
			t.Fatal(err)
		}
		for lv := int64(1); lv <= 25; lv++ {
			if err := e.UnlockDecoration(r, "unlockBorder", id); err != nil {
				t.Fatal(err)
			}
			if Get(r, Key(30003, id)) != lv || Get(r, Key(13005, token)) != 26-lv || Get(r, Key(22003, id)) != -1 {
				t.Fatal("border upgrade state", id, lv)
			}
			g, err := e.combatGiant(r, 102001, 1)
			if err != nil {
				t.Fatal(err)
			}
			if id == 255 && (g.HP <= base.HP || g.Attack != base.Attack) {
				t.Fatal("life border effect", lv)
			}
			if id == 502 && (g.Attack <= base.Attack || g.HP != base.HP) {
				t.Fatal("attack border effect", lv)
			}
			again, err := e.combatGiant(r, 102001, 1)
			if err != nil || !reflect.DeepEqual(again, g) {
				t.Fatal("border bonus stacked", err)
			}
		}
		if !IsRefusal(e.UnlockDecoration(r, "unlockBorder", id)) || Get(r, Key(13005, token)) != 1 {
			t.Fatal("max border charged")
		}
	}
}
