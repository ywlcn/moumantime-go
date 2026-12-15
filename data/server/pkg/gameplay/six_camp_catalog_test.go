package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampCatalogTransactionsAndNativeWire(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 6, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	wire := map[string]any{}
	for _, id := range []int64{812, 815, 859, 860, 861} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			now = time.Unix(start+6*3600, 0)
			actor := &storage.Role{ID: 1, Account: "six-catalog-actor", Attributes: map[string]any{}}
			shared := &storage.Role{ID: 3, Account: "six-catalog-world", Attributes: map[string]any{}}
			actor.Set(Key(2004, sixCampCatalogUnlock(id)), true)
			actor.Set(Key(13005, 101000), 10000)
			mall, counts, err := e.sixCampCatalogShopDetail(actor, id)
			if err != nil || len(mall) != 12 || len(counts) != 12 {
				t.Fatal("shop detail", err)
			}
			before := Get(actor, Key(13005, 101000))
			args := map[string]any{"activityId": id, "mallId": int64(1), "count": int64(1)}
			if _, err = e.SixCampCatalogShopBuy(actor, args); err != nil {
				t.Fatal(err)
			}
			if Get(actor, Key(13005, 101000)) != before-10 || Get(actor, Key(13005, 110065)) != 1 || Get(actor, Key(13005, 110066)) != 1 {
				t.Fatal("purchase award mismatch")
			}
			args["count"] = int64(10)
			if _, err = e.SixCampCatalogShopBuy(actor, args); !IsRefusal(err) {
				t.Fatal("limit accepted", err)
			}
			// Reopen serialized persisted role, then verify counts, balance and independent activity receipts.
			raw, _ := json.Marshal(actor)
			var reopened storage.Role
			if err = json.Unmarshal(raw, &reopened); err != nil {
				t.Fatal(err)
			}
			actor = &reopened
			_, counts, err = e.sixCampCatalogShopDetail(actor, id)
			if err != nil || gameconfig.Row(counts[0].(map[string]any)).N("count") != 1 {
				t.Fatal("receipt reload", err)
			}
			now = time.Unix(start+30*3600, 0)
			_, counts, _ = e.sixCampCatalogShopDetail(actor, id)
			if gameconfig.Row(counts[0].(map[string]any)).N("count") != 0 {
				t.Fatal("daily reset")
			}
			now = time.Unix(start+6*3600, 0)
			profile, isVariant := SixCampVariant(id)
			if isVariant {
				unions := &UnionRegistry{Guilds: map[int64]*UnionData{10: {ID: 10, Name: "实战联盟", Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: actor.Account}}}}}
				if err = writePrivate(shared, "unions", unions); err != nil {
					t.Fatal(err)
				}
				world, _, err := e.sixCampVariantWorld(shared, profile)
				if err != nil {
					t.Fatal(err)
				}
				st := &SixCampVariantPlayer{Period: start, EntryAt: start + 2*3600, Entered: true, Union: 10, Group: 1, Camp: (profile.Map-1)*100 + 1, Merit: 100, Troops: map[int64]*SixCampVariantTroop{}}
				world.Players[1] = st
				if err = writePrivate(shared, sixCampVariantKey(id, "world"), world); err != nil {
					t.Fatal(err)
				}
				if err = writePrivate(actor, sixCampVariantKey(id, "player"), st); err != nil {
					t.Fatal(err)
				}
				if _, err = e.SixCampVariantAchievementClaim(shared, actor, id, []int64{12601, 12602}); err != nil {
					t.Fatal(err)
				}
				if _, err = e.SixCampVariantAchievementClaim(shared, actor, id, []int64{12601}); !IsRefusal(err) {
					t.Fatal("duplicate claim", err)
				}
				if _, err = e.SixCampVariantAchievementClaim(shared, actor, id, []int64{12603}); !IsRefusal(err) {
					t.Fatal("unearned claim", err)
				}
				players := map[string]*storage.Role{actor.Account: actor}
				rankArgs := gameconfig.Row{"activityId": id, "rankType": int64(1), "bigRankType": profile.Kind}
				ranks, err := e.SixCampVariantActivityRankList(shared, actor, players, rankArgs)
				if err != nil || ranks.RankMsg.MyValue != "100" || ranks.RankMsg.MyRank != 1 {
					t.Fatal("actual rank", err)
				}
				if _, err = e.SixCampVariantRankReward(shared, actor, players, id, 1, true); !IsRefusal(err) {
					t.Fatal("early rank claim", err)
				}
				now = time.Unix(start+25*3600, 0)
				if _, err = e.SixCampVariantActivityRankList(shared, actor, players, rankArgs); err != nil {
					t.Fatal(err)
				}
				st.Merit = 9999
				world.Players[1] = st
				_ = writePrivate(shared, sixCampVariantKey(id, "world"), world)
				ranks, err = e.SixCampVariantActivityRankList(shared, actor, players, rankArgs)
				if err != nil || ranks.RankMsg.MyValue != "100" {
					t.Fatal("rank snapshot changed", err)
				}
				now = time.Unix(start+144*3600, 0)
				if _, err = e.SixCampVariantRankReward(shared, actor, players, id, 1, true); err != nil {
					t.Fatal(err)
				}
				if _, err = e.SixCampVariantRankReward(shared, actor, players, id, 1, true); !IsRefusal(err) {
					t.Fatal("rank duplicate", err)
				}
				if _, err = e.SixCampVariantRankReward(shared, actor, players, id, 2, true); err != nil {
					t.Fatal("union rank grant", err)
				}
				blob, er := json.Marshal(actor)
				if er != nil {
					t.Fatal(er)
				}
				var restored storage.Role
				if er = json.Unmarshal(blob, &restored); er != nil {
					t.Fatal(er)
				}
				players[actor.Account] = &restored
				for _, kind := range []int64{1, 2} {
					if _, er = e.SixCampVariantRankReward(shared, &restored, players, id, kind, true); !IsRefusal(er) {
						t.Fatal("rank claim after reload", kind, er)
					}
				}
			}
			var detail any
			if id == 812 {
				detail, err = e.SixCampDetail(actor, id)
			} else if id == 815 {
				detail, err = e.SixCampPeakDetail(actor)
			} else {
				detail, err = e.SixCampVariantDetail(actor, id)
			}
			if err != nil {
				t.Fatal(err)
			}
			wire[fmt.Sprint(id)] = detail
		})
	}
	if path := os.Getenv("SHIGUANG_SIX_CATALOG_WIRE"); path != "" {
		raw, err := json.MarshalIndent(wire, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
