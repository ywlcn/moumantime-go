package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func songRankFixture(t *testing.T) (*Engine, *storage.Role, *int64) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC).Unix()
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songTravelRole(t, e, "song-rank-fixture")
	r.Set(1061, 1)
	return e, r, &now
}
func songRankStock(r *storage.Role) int64 {
	var n int64
	for _, id := range songRankItems {
		n += Get(r, Key(13005, id))
	}
	return n
}
func songRankFinishTrip(t *testing.T, e *Engine, r *storage.Role, now *int64, to int64) *SongArrival {
	t.Helper()
	if _, err := e.SongTravel(r, "moveToCity", []int64{to}, 0); err != nil {
		t.Fatal(err)
	}
	*now = Get(r, 3164) + Get(r, 4164)
	out, err := e.SongTravel(r, "arriveCity", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return out.(*SongArrival)
}
func TestSongRankRealJourneyTributeScoreSettlementAndNextWeek(t *testing.T) {
	e, r, now := songRankFixture(t)
	out := songRankFinishTrip(t, e, r, now, 21)
	if songRankStock(r) != 3 {
		t.Fatal("300 real miles did not produce exactly3 curios")
	}
	awarded := int64(0)
	for i, attr := range out.AwardData.IDs {
		if songRankItem(attr/100000) >= 0 {
			awarded += out.AwardData.Counts[i]
		}
	}
	if awarded != 3 {
		t.Fatal("native award missing curios", out)
	}
	var score int64
	for i, id := range songRankItems {
		n := Get(r, Key(13005, id))
		if n > 0 {
			if _, err := e.SongRankTribute(r, id, n); err != nil {
				t.Fatal(err)
			}
			score += n * songRankPoints[i]
		}
	}
	if songRankStock(r) != 0 {
		t.Fatal("tribute not debited")
	}
	if _, err := e.SongRankTribute(r, 154100, 1); !IsRefusal(err) {
		t.Fatal("unfunded retry succeeded", err)
	}
	r.Set(5001, 999999)
	if err := e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	q, err := e.GenericActivityQuery(r, nil, SongRankActivityID, "getRank", map[string]any{"rankTid": int64(485)})
	if err != nil {
		t.Fatal(err)
	}
	rank := q.(map[string]any)
	if rank["myValue"] != score || rank["myRank"] != int64(1) {
		t.Fatal("rank score overwritten", rank)
	}
	rows := rank["list"].([]any)
	if rows[0].(map[string]any)["extra"] != "1" {
		t.Fatal("native car snapshot missing")
	}
	// A second real trip leaves stock to carry forward, without donating it.
	songRankFinishTrip(t, e, r, now, 19)
	if songRankStock(r) != 3 {
		t.Fatal("return journey production")
	}
	_, end, show := e.activityPeriod()
	*now = end
	if _, err = e.SongRankTribute(r, 154100, 1); !IsRefusal(err) {
		t.Fatal("settled period accepts tribute", err)
	}
	before := Get(r, Key(13005, 101000))
	if _, err = e.GenericActivityQuery(r, nil, SongRankActivityID, "getRankReward", map[string]any{"rankTid": int64(485)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != before+100 {
		t.Fatal("rank reward differs from configured first-place award")
	}
	if _, err = e.GenericActivityQuery(r, nil, SongRankActivityID, "getRankReward", map[string]any{"rankTid": int64(485)}); !IsRefusal(err) {
		t.Fatal("rank reward replay", err)
	}
	*now = show + 1
	if err = e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	p, err := e.activityProgress(r, SongRankActivityID)
	if err != nil || p.Score != 0 || p.Progress[songRankRemainder] != 0 || songRankStock(r) != 3 {
		t.Fatal("weekly reset changed stock or retained score")
	}
	detail, err := e.GenericActivityDetail(r, SongRankActivityID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["paramConfig"].([]any)) != 5 {
		t.Fatal("native parameters missing")
	}
}
func TestSongRankRefusalRemainderCrossPeriodAndCloneAtomicity(t *testing.T) {
	e, r, now := songRankFixture(t)
	before, _ := json.Marshal(r)
	for _, input := range [][2]int64{{154100, 0}, {154100, -1}, {154100, 1001}, {154002, 1}, {154100, 1}} {
		if _, err := e.SongRankTribute(r, input[0], input[1]); !IsRefusal(err) {
			t.Fatal("bad tribute", input, err)
		}
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal mutated role")
	}
	start, _, show := e.activityPeriod()
	a := NewAward()
	if err := e.songRankTravelAward(r, a, 99, start); err != nil {
		t.Fatal(err)
	}
	if songRankStock(r) != 0 {
		t.Fatal("sub-threshold mileage minted")
	}
	if err := e.songRankTravelAward(r, a, 1, start); err != nil {
		t.Fatal(err)
	}
	if songRankStock(r) != 1 {
		t.Fatal("mile remainder lost")
	}
	// Actual departure in one week cannot mint after the next week begins.
	if _, err := e.SongTravel(r, "moveToCity", []int64{21}, 0); err != nil {
		t.Fatal(err)
	}
	*now = show + 1
	if _, err := e.SongTravel(r, "arriveCity", nil, 0); err != nil {
		t.Fatal(err)
	}
	if songRankStock(r) != 1 {
		t.Fatal("old trip minted current week curios")
	}
	// Real auto arrival saves activity Data before the later report overflows.
	// The outer role clone must keep BOTH assets and private activity state atomic.
	*now = time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC).Unix()
	auto := songAutomaticRole(t, e, "song-rank-auto-atomic")
	auto.Set(1061, 1)
	if _, err := e.SongAutoRun(auto, "setAutoRunning", 1, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SongAutoRun(auto, "autoTick", 0, false, []int64{19, 21, 19}); err != nil {
		t.Fatal(err)
	}
	*now = Get(auto, 3164) + Get(auto, 4164) + 1
	auto.Set(57164, songSafeMax)
	before, _ = json.Marshal(auto)
	if _, err := e.SongAutoRun(auto, "autoTick", 0, false, []int64{19, 21, 19}); !IsRefusal(err) {
		t.Fatal("overflow not reached", err)
	}
	after, _ = json.Marshal(auto)
	if string(before) != string(after) {
		t.Fatal("failed auto arrival leaked activity Data or inventory")
	}
}

func TestSongRankPartialStockReceiptReplay(t *testing.T) {
	e, r, now := songRankFixture(t)
	songRankFinishTrip(t, e, r, now, 21)
	// A real second trip ensures at least one denomination has two items.
	songRankFinishTrip(t, e, r, now, 19)
	var tid int64
	for _, id := range songRankItems {
		if Get(r, Key(13005, id)) >= 2 {
			tid = id
			break
		}
	}
	if tid == 0 {
		t.Fatal("six actual curios must share denomination")
	}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	before := Get(r, Key(13005, tid))
	if _, err := e.SongRankTributeRequest(r, nonce, 1, tid, 1); err != nil {
		t.Fatal(err)
	}
	p, _ := e.activityProgress(r, SongRankActivityID)
	score := p.Score
	for i := 0; i < 16; i++ {
		if _, err := e.SongRankTributeRequest(r, nonce, 1, tid, 1); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, Key(13005, tid)) != before-1 {
		t.Fatal("partial-stock replay spent again")
	}
	p, _ = e.activityProgress(r, SongRankActivityID)
	if p.Score != score {
		t.Fatal("replay score")
	}
	if _, err := e.SongRankTributeRequest(r, nonce, 1, tid, 2); err == nil {
		t.Fatal("changed fingerprint accepted")
	}
	if _, err := e.SongRankTributeRequest(r, nonce, 2, tid, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SongRankTributeRequest(r, nonce, 1, tid, 1); err == nil {
		t.Fatal("stale sequence accepted")
	}
}

func TestSongRankReceiptExpiryCleanup(t *testing.T) {
	e, r, now := songRankFixture(t)
	songRankFinishTrip(t, e, r, now, 21)
	var tid int64
	for _, id := range songRankItems {
		if Get(r, Key(13005, id)) > 0 {
			tid = id
			break
		}
	}
	created := e.Sec()
	old := fmt.Sprintf("%016x", created) + "1234567890abcdef1234567890abcdef"
	if !SongRankNonceLive(old, created+8*86400-1) || SongRankNonceLive(old, created+8*86400) {
		t.Fatal("nonce boundary")
	}
	receipts := map[string]songRankReceipt{}
	for i := 0; i < 256; i++ {
		receipts[fmt.Sprintf("%016x%032x", created, i)] = songRankReceipt{1, tid, 1}
	}
	raw, _ := json.Marshal(receipts)
	r.Data["song-rank-receipts"] = raw
	*now = created + 8*86400
	if _, err := e.SongRankTributeRequest(r, old, 2, tid, 1); err == nil {
		t.Fatal("expired nonce")
	}
	fresh := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	if _, err := e.SongRankTributeRequest(r, fresh, 2, tid, 1); err != nil {
		t.Fatal("expired receipts did not clear", err)
	}
	receipts = nil
	json.Unmarshal(r.Data["song-rank-receipts"], &receipts)
	if len(receipts) != 1 {
		t.Fatal("cleanup", len(receipts))
	}
	if _, err := e.SongRankTributeRequest(r, old, 3, tid, 1); err == nil {
		t.Fatal("old identity became chargeable")
	}
}
