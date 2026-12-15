package progression

import (
	"encoding/json"
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"unicode/utf8"
)

func luckPair(v any) (gameplay.LuckCardPair, bool) {
	x, ok := v.(map[string]any)
	if !ok || len(x) != 2 {
		return gameplay.LuckCardPair{}, false
	}
	id, ok := message.Integer(x["id"])
	n, ok2 := message.Integer(x["num"])
	return gameplay.LuckCardPair{ID: id, Num: n}, ok && ok2 && id > 0 && id <= 9007199254740991 && n == 1
}
func (m *Module) registerLuckCard(reg *message.Registry) { m.registerLuckCardWorld(reg, "") }
func (m *Module) registerLuckCardWorld(reg *message.Registry, testWorld string) {
	for _, op := range []string{"enter", "openFire", "awardGroup", "awardCard", "release", "exChange", "useAbleCardList", "cancelExchange", "refuseExchange", "awardFire", "list", "searchPlayer"} {
		reg.Register("luckCard", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			x, err := message.Object(q.Data)
			if err != nil {
				return bad("invalid card fields")
			}
			fields := map[string]bool{"activityId": true}
			switch op {
			case "openFire":
				fields["num"] = true
			case "awardGroup":
				fields["groupId"] = true
			case "awardCard", "cancelExchange", "refuseExchange", "awardFire":
				fields["id"] = true
			case "release":
				for _, k := range []string{"type", "needCard", "provideCardList", "otherPlayerId"} {
					fields[k] = true
				}
			case "exChange":
				for _, k := range []string{"id", "needCard", "provideCard"} {
					fields[k] = true
				}
			case "list":
				fields["type"] = true
				fields["cardIdList"] = true
			case "searchPlayer":
				fields["searchKey"] = true
				fields["serverId"] = true
			}
			if len(fields) != len(x) {
				return bad("invalid card fields")
			}
			a := gameconfig.Row{}
			for k, v := range x {
				if !fields[k] {
					return bad("unknown card field")
				}
				switch k {
				case "needCard", "provideCard":
					c, ok := luckPair(v)
					if !ok {
						return bad("invalid card pair")
					}
					a[k] = c
				case "provideCardList":
					vs, ok := v.([]any)
					if !ok || len(vs) < 1 || len(vs) > 3 {
						return bad("invalid card offers")
					}
					list := []gameplay.LuckCardPair{}
					for _, v := range vs {
						c, ok := luckPair(v)
						if !ok {
							return bad("invalid card offer")
						}
						list = append(list, c)
					}
					a[k] = list
				case "cardIdList":
					vs, ok := v.([]any)
					if !ok || len(vs) > 99 {
						return bad("invalid card filter")
					}
					list := []int64{}
					for _, v := range vs {
						n, ok := message.Integer(v)
						if !ok || n <= 0 {
							return bad("invalid card filter ID")
						}
						list = append(list, n)
					}
					a[k] = list
				case "searchKey":
					v, ok := v.(string)
					if !ok || !utf8.ValidString(v) || utf8.RuneCountInString(v) > 40 {
						return bad("invalid player search")
					}
					a[k] = v
				case "otherPlayerId":
					if v == nil {
						a[k] = int64(0)
					} else {
						n, ok := message.Integer(v)
						if !ok || n < 0 || n > 9007199254740991 {
							return bad("invalid player ID")
						}
						a[k] = n
					}
				default:
					n, ok := message.Integer(v)
					if !ok || n <= 0 || n > 9007199254740991 {
						return bad("invalid card number")
					}
					a[k] = n
				}
			}
			if a.N("activityId") != 857 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
				return bad("card identity unavailable")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := testWorld
			if world == "" {
				world = gameplay.LuckCardWorldAccount(gameplay.Get(actor, 1061))
			}
			initial := func() *storage.Role { return gameplay.LuckCardWorldInitial(world) }
			w, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			peer, err := m.Context.Engine.LuckCardPeer(w, op, a)
			if err != nil {
				return message.Result{}, err
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired card sequence")
			}
			makers := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			if peer != "" && peer != s.Account {
				makers[peer] = func() *storage.Role { return m.Context.Initialize(peer) }
			}
			var data any
			before := map[string]string{}
			snapshots := map[string]map[string]any{}
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID || r.Account != s.Account {
					return gameplay.Deny("card identity changed")
				}
				for acc, p := range rs {
					if acc == world {
						continue
					}
					v, er := m.Context.Engine.LuckCardSnapshot(rs[world], p)
					if er != nil {
						return er
					}
					b, _ := json.Marshal(v)
					before[acc] = string(b)
				}
				currentPeer, er := m.Context.Engine.LuckCardPeer(rs[world], op, a)
				if er != nil {
					return er
				}
				if currentPeer != peer {
					return gameplay.Deny("card counterparty changed; retry")
				}
				data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "luckCard."+op, a, func(c *storage.Role) (any, error) { return m.Context.Engine.LuckCard(rs[world], c, op, a) })
				if er != nil {
					return er
				}
				for acc, p := range rs {
					if acc == world {
						continue
					}
					if er = m.Context.Engine.LuckCardProjectFromWorld(rs[world], p); er != nil {
						return er
					}
					if er = m.Context.Engine.Sync(p); er != nil {
						return er
					}
					snapshots[acc], er = m.Context.Engine.LuckCardSnapshot(rs[world], p)
					if er != nil {
						return er
					}
				}
				return nil
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			pushes := []proto.Push{}
			for acc, snap := range snapshots {
				m.Context.MarkChanged(acc)
				b, _ := json.Marshal(snap)
				code := 501601
				if op == "enter" && acc == s.Account {
					code = 501607
				}
				if !(op == "exChange" && acc == peer) {
					delete(snap, "alertCardList")
				}
				p := proto.Push{Sequence: -3, OpCode: code, Data: snap}
				if acc == s.Account {
					pushes = append(pushes, p, proto.Push{Sequence: -3, OpCode: 501609, Data: map[string]any{"changeRecordRed": snap["changeRecordRed"]}}, proto.Push{Sequence: -3, OpCode: 501610, Data: map[string]any{"privateChangeRed": snap["privateChangeRed"]}})
				} else if string(b) != before[acc] {
					m.Context.Enqueue(acc, p)
					m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 501609, Data: map[string]any{"changeRecordRed": snap["changeRecordRed"]}})
					m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 501610, Data: map[string]any{"privateChangeRed": snap["privateChangeRed"]}})
				}
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			if op == "openFire" {
				filtered := []any{}
				for i := 0; i < len(changed); i += 2 {
					if fmt.Sprint(changed[i]) != "1141" {
						filtered = append(filtered, changed[i], changed[i+1])
					}
				}
				changed = filtered
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
