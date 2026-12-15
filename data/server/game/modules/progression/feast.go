package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFeast(reg *message.Registry) { m.registerFeastWorld(reg, "") }
func (m *Module) registerFeastWorld(reg *message.Registry, testWorld string) {
	fields := map[string][]string{"enter": {}, "banquetList": {}, "levelUp": {}, "plant": {"slotIdList", "cropIdList"}, "clear": {"slotIdList"}, "harvest": {"slotIdList"}, "assist": {"targetPlayerId", "slotIdList"}, "visitArea": {"targetPlayerId"}, "assistList": {}, "speedUp": {"slotIdList", "countList"}, "unlockAreaSlot": {"slotId"}, "cook": {"dishId", "count"}, "submitOrder": {"slotId", "needItem"}, "cancelOrder": {"slotId"}, "getSettings": {}, "saveSettings": {"slotIdList", "cropIdList"}, "startAuto": {}, "endAuto": {}, "joinBanquet": {"targetPlayerId", "banquetIndex"}, "oneKeyJoinBanquet": {}, "hostBanquet": {"openTid", "count"}, "prepareBanquet": {"openTid", "count"}, "quickBanquet": {"openTid", "count"}, "visitBanquet": {"targetPlayerId"}, "reportBanquet": {"banquetIndexList"}, "getTypeTitle": {"type"}}
	for op, keys := range fields {
		reg.Register("feast", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(v string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, v)}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != len(keys)+1 {
				return bad("invalid feast fields")
			}
			a := gameconfig.Row{}
			allowed := map[string]bool{"activityId": true}
			for _, k := range keys {
				allowed[k] = true
			}
			for k, v := range obj {
				if !allowed[k] {
					return bad("unknown feast field")
				}
				array := k == "slotIdList" || k == "cropIdList" || k == "countList" || k == "banquetIndexList"
				if array {
					arr, ok := v.([]any)
					if !ok || len(arr) == 0 && k != "banquetIndexList" || len(arr) > 5000 {
						return bad("invalid feast list")
					}
					ns := []any{}
					for _, x := range arr {
						n, ok := message.Integer(x)
						if !ok || n < 0 || n > 9007199254740991 || n == 0 && (k != "cropIdList" || op != "saveSettings") {
							return bad("invalid feast list number")
						}
						ns = append(ns, n)
					}
					a[k] = ns
				} else {
					n, ok := message.Integer(v)
					if !ok || n < 1 || n > 9007199254740991 {
						return bad("invalid feast number")
					}
					a[k] = n
				}
			}
			if a.N("activityId") != 854 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("feast identity unavailable")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := testWorld
			if world == "" {
				world = gameplay.FeastWorldAccount(gameplay.Get(actor, 1061))
			}
			initial := func() *storage.Role { return gameplay.FeastWorldInitial(world) }
			w, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			peerIDs, err := m.Context.Engine.FeastPeers(w)
			if err != nil {
				return message.Result{}, err
			}
			makers := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for id, acc := range peerIDs {
				if acc == s.Account {
					continue
				}
				if op == "oneKeyJoinBanquet" || (op == "assist" || op == "joinBanquet") && id == a.N("targetPlayerId") {
					account := acc
					makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired feast sequence")
			}
			var data any
			applied := false
			var notices []gameplay.FeastNotice
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("feast identity changed")
				}
				before, er := m.Context.Engine.FeastEventState(rs[world])
				if er != nil {
					return er
				}
				data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "feast."+op, a, func(c *storage.Role) (any, error) {
					applied = true
					return m.Context.Engine.Feast(rs[world], c, rs, op, a)
				})
				if er != nil {
					return er
				}
				for account, v := range rs {
					if account != world {
						if er = m.Context.Engine.Sync(v); er != nil {
							return er
						}
						if er = m.Context.Engine.GenericActivityObserve(v); er != nil {
							return er
						}
					}
				}
				if applied {
					notices, er = m.Context.Engine.FeastNotices(rs[world], before)
				}
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			pushes := []proto.Push{}
			for account := range rs {
				if account != world {
					m.Context.MarkChanged(account)
				}
			}
			for _, n := range notices {
				p := proto.Push{Sequence: -3, OpCode: n.Opcode, Data: n.Data}
				if n.Account == s.Account {
					pushes = append(pushes, p)
				} else {
					m.Context.Enqueue(n.Account, p)
				}
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
