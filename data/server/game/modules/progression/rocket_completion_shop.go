package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) buyRocketCompletionShop(s *message.Session, q proto.Request, obj map[string]any) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("rocket actor required")
	}
	if _, err := egyptRequest(q, "activityId", "mallId", "count"); err != nil {
		return bad("invalid rocket purchase fields")
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	world := gameplay.RocketExploreWorldAccount(gameplay.Get(actor, 1061))
	nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
	if err != nil {
		return message.Result{}, err
	}
	if stale {
		return bad("expired rocket purchase")
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return gameplay.RocketExploreWorldInitial(world) }, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	var out, detail any
	roles, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID || r.Account != s.Account {
			return gameplay.Deny("rocket owner mismatch")
		}
		var er error
		out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "activity.buyMall", obj, func(c *storage.Role) (any, error) { return m.Context.Engine.RocketCompletionShopBuy(rs[world], c, obj) })
		if er != nil {
			return er
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		detail, er = m.Context.Engine.ActivityDetail(r, 841)
		return er
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return bad(err.Error())
		}
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	changed, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}}}}, nil
}
