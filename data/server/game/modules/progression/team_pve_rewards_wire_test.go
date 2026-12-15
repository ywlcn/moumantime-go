package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

func TestTeamPveRewardsRoutesWireAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	day := (now + 28800) / 86400
	week := (day-(day+3)%7)*86400 - 28800
	now = week + 11*3600
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := open()
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	nonce := time.Now().UnixNano()
	m.registerTeamPveRewards(reg)
	accounts := []string{fmt.Sprintf("team-pve-wire-%d-a", nonce), fmt.Sprintf("team-pve-wire-%d-b", nonce)}
	ids := []int64{nonce%1000000000 + 1000, nonce%1000000000 + 1001}
	level := int64(0)
	for _, row := range cfg.Tables["Leader"] {
		if row.N("leader_age") == 601 {
			level = row.N("tid")
			break
		}
	}
	if level == 0 {
		t.Fatal("eligible leader level unavailable")
	}
	for i, account := range accounts {
		_, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = ids[i]
			r.Set(5001, level)
			r.Set(1061, 1)
			r.Set(5020, now)
			r.Set(gameplay.Key(2004, 6015), 1)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			if err := e.Sync(r); err != nil {
				return err
			}
			r.Set(6301, 20)
			r.Set(gameplay.Key(2004, 2040), 1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sessions := []*message.Session{{Account: accounts[0], RoleID: ids[0], Authenticated: true}, {Account: accounts[0], RoleID: ids[0], Authenticated: true}, {Account: accounts[1], RoleID: ids[1], Authenticated: true}}
	wires := map[string]string{}
	call := func(key, op string, session *message.Session, args any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 61, Module: "teamPve", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out, err)
		}
		if want {
			b, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[key] = base64.StdEncoding.EncodeToString(b)
		}
		return out
	}
	list := call("tasks", "taskRewardList", sessions[0], nil, true)
	var taskData struct {
		RewardList []struct {
			Storey    int64
			AwardData []struct {
				Item   struct{ ID, Count int64 }
				Select []struct{ ID, Count int64 }
			}
		}
	}
	raw, err := json.Marshal(list.Response.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &taskData); err != nil {
		t.Fatal(err)
	}
	if len(taskData.RewardList) == 0 || len(taskData.RewardList[0].AwardData) < 2 {
		t.Fatal("selection row missing")
	}
	item := taskData.RewardList[0].AwardData[1].Select[0]
	call("choose", "reward", sessions[0], map[string]any{"storey": int64(10), "id": item.ID}, true)
	call("forgedChoice", "reward", sessions[0], map[string]any{"storey": int64(10), "id": int64(999999)}, false)
	call("claim", "gainStoreyAward", sessions[0], nil, true)
	call("repeatClaim", "gainStoreyAward", sessions[1], nil, false)
	call("boxList", "boxRewardList", sessions[0], nil, true)
	call("box", "boxReward", sessions[0], map[string]any{"tid": int64(10002)}, true)
	call("repeatBox", "boxReward", sessions[1], map[string]any{"tid": int64(10002)}, false)
	call("otherRoleTasks", "taskRewardList", sessions[2], nil, true)
	reopened := open()
	defer reopened.Close()
	saved, err := reopened.LoadOrCreate(accounts[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(9301, 10)) != 1 || gameplay.Get(saved, gameplay.Key(9301, 20)) != 1 || gameplay.Get(saved, gameplay.Key(12301, 10002)) < 1 {
		t.Fatal("claims lost after reopen")
	}
	other, err := reopened.LoadOrCreate(accounts[1], nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(other, gameplay.Key(9301, 10)) != 0 {
		t.Fatal("cross-role reward state leaked")
	}
	if file := os.Getenv("SHIGUANG_TEAM_PVE_REWARD_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
