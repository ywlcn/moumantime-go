package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
)

func (m *Module) registerTransport(reg *message.Registry) {
	for _, op := range []string{"enter", "draw", "drawLog", "giveGift"} {
		reg.Register("transport", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			id, ok := message.Integer(obj["activityId"])
			valid := err == nil && ok && id == 847
			var region, count int64
			var high bool
			gifts := map[int64]int64{}
			switch op {
			case "enter", "drawLog":
				valid = valid && len(obj) == 1
			case "draw":
				region, ok = message.Integer(obj["regionId"])
				valid = valid && ok
				count, ok = message.Integer(obj["count"])
				valid = valid && ok
				high, ok = obj["isHigh"].(bool)
				valid = valid && ok && len(obj) == 4
			case "giveGift":
				items, er := message.Object(obj["giftMap"])
				valid = valid && er == nil && len(obj) == 2
				for k, v := range items {
					n, ok := message.Integer(v)
					tid, er := strconv.ParseInt(k, 10, 64)
					valid = valid && ok && er == nil && tid > 0 && strconv.FormatInt(tid, 10) == k
					gifts[tid] = n
				}
			}
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid transport request")}, nil
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired transport request")}, nil
			}
			if op == "draw" {
				return m.transportDrawNotice(s, q, obj, nonce, region, count, high)
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "transport."+op, obj, func(actor *storage.Role) (any, error) {
					return m.Context.Engine.Transport(actor, op, region, count, high, gifts)
				})
			})
		})
	}
}

func (m *Module) transportDrawNotice(s *message.Session, q proto.Request, obj map[string]any, nonce string, region, count int64, high bool) (message.Result, error) {
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	scope, err := m.Context.Engine.ChatScope(actor, "1005-847")
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	var out any
	var conditions []any
	roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{
		s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
		scope:     func() *storage.Role { return gameplay.ChatInitial(scope) },
	}, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID {
			return gameplay.Deny("transport role mismatch")
		}
		current, er := m.Context.Engine.ChatScope(r, "1005-847")
		if er != nil || current != scope {
			return gameplay.Deny("transport notice scope changed")
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		observed := map[string]any{}
		for k, v := range r.Attributes {
			observed[k] = v
		}
		out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "transport.draw", obj, func(clone *storage.Role) (any, error) {
			return m.Context.Engine.Transport(clone, "draw", region, count, high, nil, rs[scope])
		})
		if er != nil {
			return er
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		if er = m.Context.Engine.ObserveActivities(r, observed); er != nil {
			return er
		}
		conditions = m.Context.Engine.ActivityConditions(r)
		return nil
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	changed, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": conditions}}}}, nil
}
