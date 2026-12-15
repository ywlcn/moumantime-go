package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const laurelWorldAccount = "\x00system/laurel-868"

func laurelInitial() *storage.Role {
	return &storage.Role{Account: laurelWorldAccount, ID: 9000000000868, Attributes: map[string]any{}}
}

func (m *Module) registerLaurel(reg *message.Registry) {
	for _, op := range []string{"getActivityInfo", "prayer", "openBox", "getPrizeReports"} {
		reg.Register("laurel", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			if q.Data == nil && op == "getActivityInfo" {
				obj, err = map[string]any{}, nil
			}
			valid := err == nil
			switch op {
			case "getActivityInfo":
				valid = valid && len(obj) == 0
			case "prayer":
				_, ok := obj["ten"].(bool)
				valid = valid && ok && len(obj) == 1
			case "openBox":
				_, ok := message.Integer(obj["boxId"])
				valid = valid && ok && len(obj) == 1
			case "getPrizeReports":
				_, ok := message.Integer(obj["count"])
				valid = valid && ok && len(obj) == 1
			}
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid laurel request")}, nil
			}
			nonce := ""
			if op == "prayer" || op == "openBox" {
				var stale bool
				nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
				if err != nil {
					return message.Result{}, err
				}
				if stale {
					return message.Result{Response: proto.Refuse(q.Sequence, "expired laurel request")}, nil
				}
			}
			var out any
			var notice *gameplay.LaurelNotice
			var audience []gameplay.LaurelAudience
			var conditions []any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{
				s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, laurelWorldAccount: laurelInitial,
			}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("laurel role mismatch")
				}
				if er := m.Context.Engine.Sync(r); er != nil {
					return er
				}
				run := func(actor *storage.Role) (any, error) {
					var er error
					var result any
					result, notice, audience, er = m.Context.Engine.LaurelCommand(rs[laurelWorldAccount], actor, op, gameconfig.Row(obj))
					return result, er
				}
				var er error
				if nonce != "" {
					out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "laurel."+op, obj, run)
				} else {
					out, er = run(r)
				}
				if er != nil {
					return er
				}
				if er = m.Context.Engine.Sync(r); er != nil {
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
			if notice != nil {
				for _, a := range audience {
					m.Context.Enqueue(a.Account, proto.Push{Sequence: -3, OpCode: 2501004, Data: &gameplay.LaurelNoticePush{Engine: m.Context.Engine, World: laurelWorldAccount, Account: a.Account, Audience: a.ID, Notice: *notice}})
				}
			}
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": conditions}}}}, nil
		})
	}
}
