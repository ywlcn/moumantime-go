package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerRocketMake(reg *message.Registry, scope ...string) {
	world := rocketWorldAccount
	if len(scope) > 0 {
		world = scope[0]
	}
	for _, op := range []string{"enter", "make", "launch", "rocketList", "rocketSearch", "rocketInfo", "board", "setting", "recordList", "settle", "groupInfo", "urgent"} {
		reg.Register("rocketMake", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("rocket actor required")
			}
			fields := []string{"activityId"}
			switch op {
			case "make":
				fields = append(fields, "count")
			case "launch":
				fields = append(fields, "itemId")
			case "rocketList":
				fields = append(fields, "page", "emptyOnly", "suitQualityList")
			case "rocketSearch":
				fields = append(fields, "name", "playerId")
			case "rocketInfo", "urgent":
				fields = append(fields, "launchId")
			case "board":
				fields = append(fields, "launchId", "seatIndex", "giantId", "spacesuitId")
			case "setting":
				fields = append(fields, "message", "suitQualityList")
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad("invalid rocket request")
			}
			allowed := map[string]bool{}
			for _, f := range fields {
				allowed[f] = true
			}
			// Native login red-dot snapshot sends quality:0 (no quality filter).
			// The list page omits it; unsupported quality filters remain refused.
			if op == "rocketList" {
				allowed["quality"] = true
				if value, exists := obj["quality"]; exists {
					quality, valid := message.Integer(value)
					if !valid || quality != 0 {
						return bad("unsupported rocket quality filter")
					}
				}
			}
			for f := range obj {
				if !allowed[f] {
					return bad("unknown rocket argument")
				}
			}
			for _, f := range fields {
				if op == "rocketSearch" && (f == "name" || f == "playerId") {
					continue
				}
				if _, exists := obj[f]; !exists {
					return bad("missing rocket argument")
				}
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || id != gameplay.RocketActivityID {
				return bad("unknown rocket activity")
			}
			in := gameplay.RocketMakeInput{}
			ints := map[string]*int64{"count": &in.Count, "itemId": &in.ItemID, "launchId": &in.LaunchID, "seatIndex": &in.SeatIndex, "giantId": &in.GiantID, "spacesuitId": &in.SpacesuitID, "page": &in.Page, "playerId": &in.PlayerID}
			for k, p := range ints {
				if v, exists := obj[k]; exists {
					*p, ok = message.Integer(v)
					if !ok || *p < 0 || *p > 9007199254740991 {
						return bad("invalid rocket integer")
					}
				}
			}
			for k, p := range map[string]*string{"message": &in.Message, "name": &in.Name} {
				if v, exists := obj[k]; exists {
					*p, ok = v.(string)
					if !ok {
						return bad("invalid rocket text")
					}
				}
			}
			if v, exists := obj["emptyOnly"]; exists {
				in.EmptyOnly, ok = v.(bool)
				if !ok {
					return bad("invalid empty filter")
				}
			}
			if v, exists := obj["suitQualityList"]; exists {
				a, yes := v.([]any)
				if !yes || len(a) > 3 {
					return bad("invalid suit filter")
				}
				for _, v := range a {
					n, yes := message.Integer(v)
					if !yes {
						return bad("invalid suit quality")
					}
					in.Qualities = append(in.Qualities, n)
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired rocket request")
			}
			initWorld := func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000841, Attributes: map[string]any{}}
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			noticeScope, err := m.Context.Engine.RocketNoticeScope(actor)
			if gameplay.IsRefusal(err) {
				return bad(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			retry := errors.New("rocket membership changed")
			var roles map[string]*storage.Role
			var out any
			for attempt := 0; attempt < 8; attempt++ {
				snapshot, er := m.Context.Store.LoadOrCreate(world, initWorld)
				if er != nil {
					return message.Result{}, er
				}
				accounts, er := gameplay.RocketMakeAccounts(snapshot)
				if er != nil {
					return message.Result{}, er
				}
				inits := map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				inits[noticeScope] = func() *storage.Role { return gameplay.ChatInitial(noticeScope) }
				for _, a := range accounts {
					if a == s.Account {
						continue
					}
					inits[a] = func() *storage.Role { return m.Context.Initialize(a) }
				}
				roles, err = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
					accounts, er := gameplay.RocketMakeAccounts(rs[world])
					if er != nil {
						return er
					}
					for _, a := range accounts {
						if rs[a] == nil {
							return retry
						}
					}
					r := rs[s.Account]
					if r.ID != s.RoleID {
						return gameplay.Deny("rocket owner mismatch")
					}
					if er = m.Context.Engine.Sync(r); er != nil {
						return er
					}
					query := op == "enter" || op == "groupInfo" || op == "recordList" || op == "rocketInfo" || op == "rocketList" || op == "rocketSearch"
					if query {
						out, er = m.Context.Engine.RocketMakeWithNotice(rs[world], r, rs[noticeScope], op, in)
					} else {
						out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "rocketMake."+op, obj, func(c *storage.Role) (any, error) {
							return m.Context.Engine.RocketMakeWithNotice(rs[world], c, rs[noticeScope], op, in)
						})
					}
					if er != nil {
						return er
					}
					for a, p := range rs {
						if a != world && a != noticeScope {
							if er = m.Context.Engine.RocketMakeRefresh(rs[world], p); er != nil {
								return er
							}
						}
					}
					return nil
				})
				if !errors.Is(err, retry) {
					break
				}
			}
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, retry) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			for a := range roles {
				if a != world && a != noticeScope {
					m.Context.MarkChanged(a)
				}
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
		})
	}
}
