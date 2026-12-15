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

func luckFixture(t *testing.T) (*Engine, *storage.Role, *storage.Role, *storage.Role) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
	w := LuckCardWorldInitial("luck-world")
	makeRole := func(id int64) *storage.Role {
		r := &storage.Role{ID: id, Account: fmt.Sprint("luck-", id), Attributes: map[string]any{}}
		r.Set(Key(2004, 5201), 1)
		r.Set(1061, 1)
		r.Set(7001, fmt.Sprint("集卡玩家", id))
		if err := e.Grant(r, NewAward(), 101000, 1000); err != nil {
			t.Fatal(err)
		}
		if _, err := e.LuckCard(w, r, "enter", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := e.GenericActivityCommand(r, 857, "buyMall", map[string]any{"mallId": int64(4), "count": int64(100)}); err != nil {
			t.Fatal(err)
		}
		return r
	}
	return e, w, makeRole(601), makeRole(602)
}
func TestLuckCardProducerDrawExchangeAndNativeFixture(t *testing.T) {
	e, w, a, b := luckFixture(t)
	call := func(r *storage.Role, op string, x gameconfig.Row) any {
		v, err := e.LuckCard(w, r, op, x)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return v
	}
	var draw any
	for i := 0; i < 40; i++ {
		for _, r := range []*storage.Role{a, b} {
			draw = call(r, "openFire", gameconfig.Row{"num": int64(1)})
		}
	}
	if Get(a, Key(13005, 128001)) != 60 || Get(a, 1141) != 40 {
		t.Fatal("draw physical cost/count")
	}
	state, _ := e.luckWorld(w)
	am, bm := state.Members[a.ID], state.Members[b.ID]
	need, provide := int64(0), int64(0)
	for _, x := range luckCardIDs {
		if bm.Cards[x] < 1 {
			continue
		}
		for _, y := range luckCardIDs {
			if y != x && am.Cards[y] > 0 && x/10000 == y/10000 {
				need, provide = x, y
				break
			}
		}
		if need != 0 {
			break
		}
	}
	if need == 0 {
		t.Fatal("40 real draws yielded no same-quality trade pair")
	}
	release := gameconfig.Row{"type": int64(2), "needCard": LuckCardPair{need, 1}, "provideCardList": []LuckCardPair{{provide, 1}}, "otherPlayerId": b.ID}
	beforeA, beforeB := am.Cards[provide], bm.Cards[need]
	call(a, "release", release)
	state, _ = e.luckWorld(w)
	offer := int64(0)
	for id := range state.Offers {
		offer = id
	}
	if e.luckAvailable(state, state.Members[a.ID], provide) != beforeA-1 {
		t.Fatal("reservation missing")
	}
	result := call(b, "exChange", gameconfig.Row{"id": offer, "needCard": LuckCardPair{provide, 1}, "provideCard": LuckCardPair{need, 1}})
	state, _ = e.luckWorld(w)
	if state.Members[a.ID].Cards[provide] != beforeA-1 || state.Members[b.ID].Cards[need] != beforeB-1 || state.Offers[offer].Status != 2 {
		t.Fatal("exchange not exact")
	}
	if _, err := e.LuckCard(w, b, "exChange", gameconfig.Row{"id": offer, "needCard": LuckCardPair{provide, 1}, "provideCard": LuckCardPair{need, 1}}); !IsRefusal(err) {
		t.Fatal("duplicate trade", err)
	}
	reward := call(b, "awardCard", gameconfig.Row{"id": provide})
	if _, err := e.LuckCard(w, b, "awardCard", gameconfig.Row{"id": provide}); !IsRefusal(err) {
		t.Fatal("duplicate card award", err)
	}
	call(a, "awardFire", gameconfig.Row{"id": int64(1)})
	if Get(a, Key(13005, 128001)) != 61 {
		t.Fatal("visitor gift not inventory")
	}
	if _, err := e.LuckCard(w, a, "awardFire", gameconfig.Row{"id": int64(2)}); !IsRefusal(err) {
		t.Fatal("future day visitor")
	}
	value, err := e.Value(a, []any{int64(212), []any{int64(1)}})
	if err != nil || value != 61 {
		t.Fatal("original condition212 inventory", value, err)
	}
	detail, err := e.GenericActivityDetail(a, 857)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := e.LuckCardSnapshot(w, a)
	list := call(b, "list", gameconfig.Row{"type": int64(3), "cardIdList": []int64{}})
	if out := os.Getenv("LUCK_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(map[string]any{"detail": detail, "snapshot": snapshot, "draw": draw, "exchange": result, "award": reward, "list": list})
		if err := os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.LuckCardUISetting(a, 1141, 41); !IsRefusal(err) {
		t.Fatal("forged draw ack")
	}
	if err := e.LuckCardUISetting(a, 1141, 40); err != nil {
		t.Fatal(err)
	}
	if err := e.LuckCardUISetting(a, 2141, 1); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }
	if err := e.LuckCardProject(a); err != nil {
		t.Fatal(err)
	}
	if Get(a, 1141) != 0 || Get(a, 2141) != 0 {
		t.Fatal("new week stale progress")
	}
}

func TestLuckCardReservationSetAndExpiryBoundaries(t *testing.T) {
	e, w, a, b := luckFixture(t)
	state, _ := e.luckWorld(w)
	// Deterministic balance fixtures isolate set/escrow rules; producer and
	// random draw paths are exercised separately above and in the real DB test.
	for _, id := range []int64{11001, 11002, 11003, 11004, 11005} {
		state.Members[a.ID].Cards[id] = 2
	}
	state.Members[b.ID].Cards[12001] = 1
	if err := writePrivate(w, "luck-card:v1", state); err != nil {
		t.Fatal(err)
	}
	call := func(r *storage.Role, op string, x gameconfig.Row) any {
		v, err := e.LuckCard(w, r, op, x)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return v
	}
	release := gameconfig.Row{"type": int64(1), "needCard": LuckCardPair{12001, 1}, "provideCardList": []LuckCardPair{{11001, 1}}, "otherPlayerId": int64(0)}
	call(a, "release", release)
	state, _ = e.luckWorld(w)
	sid := int64(0)
	for id := range state.Offers {
		sid = id
	}
	call(a, "awardGroup", gameconfig.Row{"groupId": int64(11)})
	if _, err := e.LuckCard(w, a, "awardGroup", gameconfig.Row{"groupId": int64(11)}); !IsRefusal(err) {
		t.Fatal("reserved card consumed by set", err)
	}
	if _, err := e.LuckCard(w, b, "cancelExchange", gameconfig.Row{"id": sid}); !IsRefusal(err) {
		t.Fatal("foreign cancel", err)
	}
	call(a, "cancelExchange", gameconfig.Row{"id": sid})
	call(a, "awardGroup", gameconfig.Row{"groupId": int64(11)})
	if Get(a, Key(13005, 101000)) != 520 {
		t.Fatal("set rewards not exact")
	}
	state, _ = e.luckWorld(w)
	if state.Members[a.ID].Cards[11001] != 0 || len(state.Members[a.ID].Cards) != 5 {
		t.Fatal("collection history lost")
	}
	state.Members[a.ID].Cards[11001] = 1
	writePrivate(w, "luck-card:v1", state)
	release["type"] = int64(2)
	release["otherPlayerId"] = b.ID
	call(a, "release", release)
	state, _ = e.luckWorld(w)
	for id, o := range state.Offers {
		if o.Status == 1 {
			sid = id
		}
	}
	if _, err := e.LuckCard(w, a, "refuseExchange", gameconfig.Row{"id": sid}); !IsRefusal(err) {
		t.Fatal("owner refused recipient offer", err)
	}
	call(b, "refuseExchange", gameconfig.Row{"id": sid})
	call(a, "release", release)
	e.Now = func() time.Time { return time.Date(2026, 10, 20, 12, 0, 1, 0, time.UTC) }
	cards := call(a, "useAbleCardList", nil).(map[string]any)["cardList"].([]LuckCardPair)
	if cards[0].Num != 1 {
		t.Fatal("expired reservation not released")
	}
	state, _ = e.luckWorld(w)
	for _, o := range state.Offers {
		if o.Status == 1 {
			t.Fatal("expired offer remains active")
		}
	}
}
