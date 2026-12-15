package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerRocketExplore(reg *message.Registry, scope ...string) {
	for _, op := range []string{"enter", "heartBeat", "leave", "launchShip", "playerInfo", "planetInfo", "settlePlanet", "claimPioneerAward", "setEmpire", "galaxyMap"} {
		reg.Register("rocketExplore", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("rocket actor required")
			}
			fields := []string{"activityId"}
			switch op {
			case "launchShip":
				fields = append(fields, "itemId")
			case "playerInfo":
				fields = append(fields, "targetPlayerIdList")
			case "planetInfo":
				fields = append(fields, "planetId", "settlerCount")
			case "settlePlanet":
				fields = append(fields, "planetId")
			case "claimPioneerAward":
				fields = append(fields, "targetPlayerId")
			case "setEmpire":
				fields = append(fields, "empireName", "empireFlagId", "empireMotto")
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad("invalid rocket fields")
			}
			a := gameconfig.Row{}
			for k, v := range obj {
				switch k {
				case "empireName", "empireMotto":
					str, ok := v.(string)
					if !ok || len(str) > 200 {
						return bad("invalid empire text")
					}
					a[k] = str
				case "targetPlayerIdList":
					list, ok := v.([]any)
					if !ok || len(list) == 0 || len(list) > 100 {
						return bad("invalid pioneer list")
					}
					ids := []any{}
					seen := map[int64]bool{}
					for _, raw := range list {
						n, ok := message.Integer(raw)
						if !ok || n <= 0 || n > 9007199254740991 || seen[n] {
							return bad("invalid pioneer identity")
						}
						seen[n] = true
						ids = append(ids, n)
					}
					a[k] = ids
				default:
					n, ok := message.Integer(v)
					if !ok || n > 9007199254740991 || n < -9007199254740991 || n < 0 && !(op == "settlePlanet" && k == "planetId") || n == 0 && k != "settlerCount" {
						return bad("invalid rocket number")
					}
					a[k] = n
				}
			}
			if a.N("activityId") != gameplay.RocketActivityID {
				return bad("unknown rocket activity")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := gameplay.RocketExploreWorldAccount(gameplay.Get(actor, 1061))
			if len(scope) > 0 {
				world = scope[0]
			}
			initial := func() *storage.Role { return gameplay.RocketExploreWorldInitial(world) }
			w, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			needed, err := m.Context.Engine.RocketExploreNeedsRoster(w)
			if err != nil {
				return message.Result{}, err
			}
			var roster []*storage.Role
			if needed {
				period, _, _, _ := m.Context.Engine.RocketWindow()
				roster, err = m.Context.Store.RocketPioneers(gameplay.Get(actor, 1061), period)
				if err != nil {
					return message.Result{}, err
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired rocket request")
			}
			makers := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			var out any
			applied := false
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID || r.Account != s.Account {
					return gameplay.Deny("rocket owner mismatch")
				}
				var er error
				out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "rocketExplore."+op, a, func(c *storage.Role) (any, error) {
					applied = true
					return m.Context.Engine.RocketExplore(rs[world], c, roster, op, a)
				})
				if er != nil {
					return er
				}
				return m.Context.Engine.Sync(r)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			if applied && op == "launchShip" {
				accounts, er := m.Context.Engine.RocketExploreInviteAccounts(rs[world])
				if er != nil {
					return message.Result{}, er
				}
				notice := map[string]any{"activityId": gameplay.RocketActivityID, "planet": out.(map[string]any)["planet"]}
				for _, account := range accounts {
					if account != s.Account {
						m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2800120, Data: notice})
					}
				}
			}
			m.Context.MarkChanged(s.Account)
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
