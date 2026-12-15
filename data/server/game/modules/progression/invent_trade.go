package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const inventMarketAccount = "\x00system/invent-market"

func inventMarketInitial() *storage.Role {
	return &storage.Role{ID: 9000000000333, Account: inventMarketAccount, Attributes: map[string]any{}}
}

func parseInventTrade(op string, data any) (gameplay.InventTradeRequest, error) {
	q := gameplay.InventTradeRequest{Page: 1}
	obj := map[string]any{}
	var err error
	if data != nil {
		obj, err = message.Object(data)
		if err != nil {
			return q, gameplay.Deny("invalid invention trade request")
		}
	}
	allowed := map[string]bool{}
	required := []string{}
	switch op {
	case "getTradeList":
		for _, k := range []string{"tid", "sellerId", "typeTid", "slotTid", "effectId", "propEffectIds", "fixProps", "qualities", "favorite", "sortType", "sortAsc", "page"} {
			allowed[k] = true
		}
	case "getMyTradeList":
	case "getTradeRecord":
		required = []string{"isBuy"}
	case "buy":
		required = []string{"inventId", "price"}
		allowed["password"] = true
	case "putOnSale":
		required = []string{"inventId", "price", "durationHour", "anonymous"}
		allowed["password"] = true
	case "updateListingPrice":
		required = []string{"inventId", "price", "anonymous"}
		allowed["password"] = true
	case "delist":
		required = []string{"inventId"}
		allowed["password"] = true
	case "toggleFavorite":
		required = []string{"inventId", "favorited"}
	default:
		return q, gameplay.Deny("unknown invention trade operation")
	}
	for _, k := range required {
		allowed[k] = true
		if raw, ok := obj[k]; !ok || raw == nil {
			return q, gameplay.Deny("missing invention trade argument")
		}
	}
	for k := range obj {
		if !allowed[k] {
			return q, gameplay.Deny("unexpected invention trade argument")
		}
	}
	for k, p := range map[string]*int64{"inventId": &q.InventID, "price": &q.Price, "durationHour": &q.Duration, "sellerId": &q.SellerID, "typeTid": &q.TypeID, "slotTid": &q.SlotID, "sortType": &q.SortType, "page": &q.Page} {
		if raw, ok := obj[k]; ok && raw != nil {
			n, valid := message.Integer(raw)
			if !valid || n < 0 || n > 9007199254740991 {
				return q, gameplay.Deny("invalid invention trade number")
			}
			*p = n
		}
	}
	for k, p := range map[string]*bool{"anonymous": &q.Anonymous, "favorite": &q.Favorite, "favorited": &q.Favorite, "sortAsc": &q.SortAsc, "isBuy": &q.IsBuy} {
		if raw, ok := obj[k]; ok && raw != nil {
			b, valid := raw.(bool)
			if !valid {
				return q, gameplay.Deny("invalid invention trade flag")
			}
			*p = b
		}
	}
	if raw, ok := obj["password"]; ok && raw != nil {
		q.Password, _ = raw.(string)
		if q.Password == "" {
			return q, gameplay.Deny("invalid invention secondary password")
		}
	}
	for k, p := range map[string]*[]int64{"tid": &q.Tids, "effectId": &q.Effects, "propEffectIds": &q.PropEffects, "fixProps": &q.FixProps, "qualities": &q.Qualities} {
		if raw, ok := obj[k]; ok && raw != nil {
			list, er := integers(raw)
			if er != nil || len(list) > 100 {
				return q, gameplay.Deny("invalid invention trade filter")
			}
			for _, n := range list {
				if n <= 0 {
					return q, gameplay.Deny("invalid invention trade filter id")
				}
			}
			*p = list
		}
	}
	if op != "getTradeList" && op != "getMyTradeList" && op != "getTradeRecord" && q.InventID <= 0 {
		return q, gameplay.Deny("missing invention trade instance")
	}
	return q, nil
}

func (m *Module) registerInventTrade(reg *message.Registry) {
	m.registerInventTradeWorld(reg, inventMarketAccount)
}
func (m *Module) registerInventTradeWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getTradeList", "getMyTradeList", "buy", "putOnSale", "updateListingPrice", "delist", "toggleFavorite", "getTradeRecord"} {
		reg.Register("invent", op, func(s *message.Session, req proto.Request) (message.Result, error) {
			q, err := parseInventTrade(op, req.Data)
			if err != nil {
				return message.Result{Response: proto.Refuse(req.Sequence, err.Error())}, nil
			}
			initWorld := func() *storage.Role { r := inventMarketInitial(); r.Account = world; return r }
			for retry := 0; retry < 4; retry++ {
				shared, er := m.Context.Store.LoadOrCreate(world, initWorld)
				if er != nil {
					return message.Result{}, er
				}
				seller, er := gameplay.InventTradeSeller(shared, q.InventID)
				if er != nil {
					return message.Result{}, er
				}
				init := map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				if op == "buy" && seller != "" {
					account := seller
					init[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
				var data any
				var delivered bool
				var soldAccount string
				roles, er := m.Context.Store.TransactionMany(init, func(roles map[string]*storage.Role) error {
					actor := roles[s.Account]
					if actor.ID != s.RoleID {
						return gameplay.Deny("invention trade role ownership mismatch")
					}
					current, er := gameplay.InventTradeSeller(roles[world], q.InventID)
					if er != nil {
						return er
					}
					if op == "buy" && current != "" && roles[current] == nil {
						return gameplay.ErrInventTradeParticipants
					}
					for account, r := range roles {
						if account != world {
							if er = m.Context.Engine.Sync(r); er != nil {
								return er
							}
						}
					}
					before, er := m.Context.Engine.InventSnapshot(actor)
					if er != nil {
						return er
					}
					existed := false
					for _, v := range before.InventList {
						if v.ID == q.InventID {
							existed = true
						}
					}
					data, er = m.Context.Engine.InventTrade(roles[world], actor, roles, op, q)
					if er != nil {
						return er
					}
					if op == "buy" && !existed {
						after, er := m.Context.Engine.InventSnapshot(actor)
						if er != nil {
							return er
						}
						for _, v := range after.InventList {
							if v.ID == q.InventID {
								delivered = true
								soldAccount = current
							}
						}
					}
					for account, r := range roles {
						if account != world {
							if er = m.Context.Engine.Sync(r); er != nil {
								return er
							}
						}
					}
					return nil
				})
				if errors.Is(er, gameplay.ErrInventTradeParticipants) {
					continue
				}
				if er != nil {
					if gameplay.IsRefusal(er) {
						return message.Result{Response: proto.Refuse(req.Sequence, er.Error())}, nil
					}
					return message.Result{}, er
				}
				actor := roles[s.Account]
				changed, er := actor.Snapshot()
				if er != nil {
					return message.Result{}, er
				}
				snapshot, er := m.Context.Engine.InventSnapshot(actor)
				if er != nil {
					return message.Result{}, er
				}
				out := message.Result{Response: proto.Response{Sequence: req.Sequence, Data: data, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 612054, Data: snapshot}}}
				m.Context.MarkChanged(s.Account)
				if delivered {
					listing := data.(gameplay.InventListing)
					out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 612052, Data: map[string]any{"ret": int64(0), "inventId": q.InventID, "invent": listing.Invent}})
					peer := roles[soldAccount]
					peerSnapshot, er := m.Context.Engine.InventSnapshot(peer)
					if er != nil {
						return message.Result{}, er
					}
					m.Context.MarkChanged(soldAccount)
					m.Context.Enqueue(soldAccount, proto.Push{Sequence: -3, OpCode: 612054, Data: peerSnapshot})
					m.Context.Enqueue(soldAccount, proto.Push{Sequence: -3, OpCode: 612051, Data: map[string]any{"inventId": q.InventID}})
				}
				return out, nil
			}
			return message.Result{Response: proto.Refuse(req.Sequence, "invention listing changed; retry")}, nil
		})
	}
}
