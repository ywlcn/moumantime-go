package gameplay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWonderlandRecordsActualState(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(p+2*86400, 0) }
	world := &storage.Role{ID: 9000000000611, Account: "records-world", Attributes: map[string]any{}}
	r := teamPveTestRole(t, e, 32001, "records-player")
	r.Set(Key(2004, 6160), 1)
	r.Set(Key(2004, 116), 1)
	r.Set(5015, 1)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(13005, 170120), 10)
	roles := map[string]*storage.Role{r.Account: r}
	if _, err := e.WonderlandFoundation(world, r, "enterActivity", 819); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WonderlandMove(world, r, 819, 1, WonderlandPosition{25, 15}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := e.WonderlandExplore(world, r, 819, WonderlandPosition{25, 14}); err != nil {
		t.Fatal(err)
	}
	wire := map[string]any{}
	for _, op := range []string{"userLog", "unionLog", "getBossMember", "autoRewardLst", "clearAutoReward"} {
		v, err := e.WonderlandRecords(world, r, roles, op, 819, 0)
		if err != nil {
			t.Fatalf("%s %v", op, err)
		}
		wire[op] = v
	}
	logs := wire["userLog"].(map[string]any)["logList"].([]any)
	if len(logs) != 1 || logs[0].(map[string]any)["userId"] != r.ID {
		t.Fatal("logs not derived from real exploration")
	}
	members := wire["getBossMember"].(map[string]any)["bossMember"].([]map[string]any)
	if len(members) != 1 || members[0]["score"] != int64(1) {
		t.Fatal("real score not projected")
	}
	// Explicit isolated guardian fixture for rank projection, no award production.
	u, _ := readPrivate[*WonderlandUser](r, wonderUserKey)
	book, _ := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	g := book.Groups[u.Group]
	g.Guardians = map[int64]*WonderlandGuardian{1: {Island: 1, Monster: 6, HP: 100, Damage: 25, Finder: r.ID, Contributions: map[int64]*WonderlandContribution{r.ID: {Damage: 25, Time: e.Sec()}}}}
	if err := writePrivate(world, wonderWorldKey, book); err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(r, wonderBattleKey, &WonderlandBattle{Period: p, Floor: 1, Island: 1, Group: u.Group, Entered: true}); err != nil {
		t.Fatal(err)
	}
	rank, err := e.WonderlandRecords(world, r, roles, "bossRank", 819, 6)
	if err != nil {
		t.Fatal(err)
	}
	wire["bossRank"] = rank
	if rank.(map[string]any)["rankList"].([]map[string]any)[0]["reBlood"] != int64(25) {
		t.Fatal("rank attribution incorrect")
	}
	if _, err = e.WonderlandRecords(world, r, roles, "bossRank", 819, 7); !IsRefusal(err) {
		t.Fatal("foreign boss accepted")
	}
	if _, err = e.WonderlandRecords(world, r, roles, "userLog", 820, 0); !IsRefusal(err) {
		t.Fatal("wrong activity accepted")
	}
	if err = writePrivate(r, "wonderland:auto-summary:v1", &WonderlandAutoSummary{Period: p, Rows: []any{map[string]any{"reward": NewAward()}}}); err != nil {
		t.Fatal(err)
	}
	before := Get(r, Key(13005, 101000))
	if _, err = e.WonderlandRecords(world, r, roles, "clearAutoReward", 819, 0); err != nil {
		t.Fatal(err)
	}
	v, err := e.WonderlandRecords(world, r, roles, "autoRewardLst", 819, 0)
	if err != nil || len(v.(map[string]any)["rewardList"].([]any)) != 0 || Get(r, Key(13005, 101000)) != before {
		t.Fatal("clear altered assets")
	}
	r.Set(Key(2004, 6160), 0)
	if _, err = e.WonderlandRecords(world, r, roles, "userLog", 819, 0); !IsRefusal(err) {
		t.Fatal("locked records accepted")
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(wire, "", "  ")
		if err = os.WriteFile(filepath.Join(d, "records-wire.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
