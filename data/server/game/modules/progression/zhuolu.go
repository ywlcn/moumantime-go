package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerZhuolu(reg *message.Registry) { m.registerZhuoluWorld(reg, "") }
func (m *Module) registerZhuoluWorld(reg *message.Registry, testWorld string) {
	fields := map[string][]string{"getUserData": {}, "recruit": {}, "openPos": {"index"}, "crusade": {}, "wearEquip": {"uniqueId", "index"}, "lockEquip": {"uniqueId", "lock"}, "recycleEquip": {"uniqueId"}, "upgradeEquip": {"uniqueId"}, "equipClear": {"uniqueId"}, "resetPos": {}, "makeBuffItem": {"itemId"}, "useItem": {"itemId", "count"}, "seeRankEquip": {"userId", "serverId"}}
	for op, keys := range fields {
		reg.Register("battleOfZhuolu", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(v string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, v)}, nil
			}
			var obj map[string]any
			var err error
			if q.Data == nil && len(keys) == 0 {
				obj = map[string]any{}
			} else {
				obj, err = message.Object(q.Data)
			}
			if err != nil || len(obj) != len(keys) {
				return bad("invalid Zhuolu fields")
			}
			a := gameconfig.Row{}
			for _, k := range keys {
				v, ok := obj[k]
				if !ok {
					return bad("missing Zhuolu field")
				}
				if op == "recycleEquip" && k == "uniqueId" {
					xs, ok := v.([]any)
					if !ok || len(xs) < 1 || len(xs) > 100 {
						return bad("invalid recycle list")
					}
					ids := []any{}
					seen := map[int64]bool{}
					for _, x := range xs {
						n, ok := message.Integer(x)
						if !ok || n <= 0 || n > 9007199254740991 || seen[n] {
							return bad("invalid recycle identity")
						}
						seen[n] = true
						ids = append(ids, n)
					}
					a[k] = ids
					continue
				}
				if k == "lock" {
					b, ok := v.(bool)
					if !ok {
						return bad("invalid equipment lock")
					}
					a[k] = b
				} else {
					n, ok := message.Integer(v)
					if !ok || n < 0 || n > 9007199254740991 || n == 0 && k != "index" && !(op == "wearEquip" && k == "uniqueId") {
						return bad("invalid Zhuolu number")
					}
					a[k] = n
				}
			}
			if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("Zhuolu identity unavailable")
			}
			role, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := testWorld
			if world == "" {
				world = gameplay.ZhuoluWorldAccount(gameplay.Get(role, 1061))
			}
			makers := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role { return gameplay.ZhuoluWorldInitial(world) }}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired Zhuolu sequence")
			}
			var data any
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("Zhuolu identity changed")
				}
				var er error
				data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "battleOfZhuolu."+op, a, func(c *storage.Role) (any, error) { return m.Context.Engine.Zhuolu(rs[world], c, op, a) })
				if er != nil {
					return er
				}
				if er = m.Context.Engine.Sync(r); er != nil {
					return er
				}
				return m.Context.Engine.GenericActivityObserve(r)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			dt, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
