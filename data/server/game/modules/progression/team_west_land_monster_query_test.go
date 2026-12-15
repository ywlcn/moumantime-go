package progression

import (
	"encoding/json"
	"os"
	"reflect"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTeamWestLandMonsterQueryRouteAndNativeStates(t *testing.T) {
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	reg, session, world := westMarkSetup(t, st, "monster-query", 1)
	ctx := &message.Context{Store: st, Engine: &gameplay.Engine{Now: func() time.Time { return time.Unix(1792400000, 0) }}, Initialize: user.Initial}
	reg = message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	query := func(chapter, point int64) message.Result {
		t.Helper()
		q := westMarkRequest(1)
		q.Operation = "queryPointMonster"
		q.Data.(map[string]any)["chapterId"] = chapter
		q.Data.(map[string]any)["pointId"] = point
		out, err := reg.Dispatch(session, q)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if query(1, 1).Response.Code == nil {
		t.Fatal("missing period accepted")
	}
	westMarkBind(t, st, world, session.Account)
	if query(1, 1).Response.Code == nil {
		t.Fatal("unmarked private point exposed")
	}
	if out, err := reg.Dispatch(session, westMarkRequest(2)); err != nil || out.Response.Code != nil {
		t.Fatal("real mark failed", err)
	}
	for id, account := range map[int64]string{2: "monster-helper", 3: "monster-outsider"} {
		_, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = id
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 8030), 1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	wire := []any{}
	for _, tc := range []struct {
		finderAttack bool
		helper       int64
		killed       bool
		want         bool
	}{
		{false, 0, false, false}, {true, 0, false, true}, {true, 2, true, true},
	} {
		_, err := st.Transaction(world, nil, func(r *storage.Role) error {
			var state gameplay.TeamWestLandExploreState
			if err := json.Unmarshal(r.Data[gameplay.TeamWestLandWorldKey], &state); err != nil {
				return err
			}
			team := state.Teams[1]
			team.Members[2] = "monster-helper"
			monster := team.Points[1]["monster"].(map[string]any)
			monster["finderAttacked"], monster["helperId"], monster["killed"] = tc.finderAttack, tc.helper, tc.killed
			if tc.killed {
				monster["leftHp"] = int64(0)
			}
			b, err := json.Marshal(state)
			r.Data[gameplay.TeamWestLandWorldKey] = b
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		beforeWorld, _ := st.LoadOrCreate(world, nil)
		beforeRole, _ := st.LoadOrCreate(session.Account, nil)
		out := query(1, 1)
		if out.Response.Code != nil || !reflect.DeepEqual(out.Response.Data, map[string]any{"assisted": tc.want, "killed": tc.killed}) {
			t.Fatal("native status", out.Response)
		}
		if len(out.Response.Changed) != 0 {
			t.Fatal("query emitted role changes")
		}
		wire = append(wire, out.Response.Data)
		session.Account, session.RoleID = "monster-helper", 2
		helper := query(1, 1)
		if helper.Response.Code != nil || !reflect.DeepEqual(helper.Response.Data, map[string]any{"assisted": tc.helper == 2, "killed": tc.killed}) {
			t.Fatal("helper status", helper.Response)
		}
		session.Account, session.RoleID = "monster-query", 1
		afterWorld, _ := st.LoadOrCreate(world, nil)
		afterRole, _ := st.LoadOrCreate(session.Account, nil)
		if !reflect.DeepEqual(beforeWorld, afterWorld) || !reflect.DeepEqual(beforeRole, afterRole) {
			t.Fatal("query changed stored state")
		}
	}
	if query(2, 1).Response.Code == nil || query(1, 2).Response.Code == nil {
		t.Fatal("wrong chapter or invented point accepted")
	}
	session.Account, session.RoleID = "monster-outsider", 3
	if query(1, 1).Response.Code == nil {
		t.Fatal("outsider saw team monster")
	}
	session.Account, session.RoleID = "monster-query", 1
	session.RoleID = 2
	if query(1, 1).Response.Code == nil {
		t.Fatal("wrong identity accepted")
	}
	session.RoleID = 1
	q := westMarkRequest(1)
	q.Operation = "queryPointMonster"
	q.Data.(map[string]any)["teamNo"] = int64(1)
	if out, err := reg.Dispatch(session, q); err != nil || out.Response.Code == nil {
		t.Fatal("extra ownership field accepted", err)
	}
	if query(1, 1).Response.Code != nil {
		t.Fatal("refusal poisoned session")
	}
	if out := os.Getenv("WEST_MONSTER_QUERY_WIRE_OUT"); out != "" {
		b, err := json.Marshal(wire)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(out, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
