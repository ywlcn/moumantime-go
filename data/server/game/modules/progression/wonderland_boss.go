package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
)

func (m *Module) wonderlandBossReward(s *message.Session, q proto.Request, world, op string, obj map[string]any) (message.Result, error) {
	day, ok := message.Integer(obj["param"])
	if str, yes := obj["param"].(string); yes {
		var err error
		day, err = strconv.ParseInt(str, 10, 64)
		ok = err == nil
	}
	if !ok || day < 0 || day > 30 {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland boss reward day")}, nil
	}
	for key := range obj {
		if key != "activityId" && key != "rankType" && key != "rankTid" && key != "param" {
			return message.Result{Response: proto.Refuse(q.Sequence, "unexpected wonderland boss reward field")}, nil
		}
	}
	var out any
	var pushes map[string][]*gameplay.WonderlandRealtimePush
	_, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("wonderland role mismatch")
		}
		var er error
		out, er = m.Context.Engine.WonderlandBossReward(rs[world], rs[s.Account], day, op != "rankState")
		if er == nil && op != "rankState" {
			pushes, er = m.Context.Engine.WonderlandRealtime(rs[world], rs[s.Account], "bossReward")
		}
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	m.enqueueWonderlandRealtime(pushes)
	if op != "rankState" {
		m.Context.MarkChanged(s.Account)
	}
	if op == "getCommonRankReward" {
		out = map[string]any{"awardData": out}
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
}
