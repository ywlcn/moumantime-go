package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) teamWestLandTaskRequest(s *message.Session, q proto.Request, mode string) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("west land authentication required")
	}
	obj, err := message.Object(q.Data)
	if err != nil {
		return bad("invalid west land task request")
	}
	id, ok := message.Integer(obj["activityId"])
	if !ok || id != 867 {
		return bad("invalid west land activity")
	}
	var ids []int64
	all := mode == "getFundsAward"
	if !all {
		ids, err = integers(obj["idList"])
		if err != nil || len(ids) == 0 || len(ids) > 24 {
			return bad("invalid west land task list")
		}
	}
	for k := range obj {
		if k != "activityId" && k != "idList" && !(all && k == "type") {
			return bad("unexpected west land task field")
		}
	}
	nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
	if err != nil {
		return message.Result{}, err
	}
	if stale {
		return bad("stale west land task request")
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	if actor.ID != s.RoleID || gameplay.Get(actor, 1061) <= 0 {
		return bad("west land actor mismatch")
	}
	world := fmt.Sprintf("\x00system/team-west-land/867/%d", gameplay.Get(actor, 1061))
	var data, detail any
	roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000867, Account: world, Attributes: map[string]any{}}
	}}, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID || gameplay.Get(r, 1061) != gameplay.Get(actor, 1061) {
			return gameplay.Deny("west land actor changed")
		}
		var er error
		data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "activity."+mode, obj, func(c *storage.Role) (any, error) {
			return m.Context.Engine.TeamWestLandTaskClaim(rs[world], c, ids, mode != "getConditionRewards", all)
		})
		if er != nil {
			return er
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		detail, er = m.Context.Engine.TeamWestLandLocalDetail(r)
		return er
	})
	if gameplay.IsRefusal(err) {
		return bad(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	changed, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}}}}, nil
}
