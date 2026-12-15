package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
)

func (m *Module) registerUnionHonor(reg *message.Registry) {
	m.registerUnionHonorWorld(reg, unionAccount)
}

func (m *Module) registerUnionHonorWorld(reg *message.Registry, world string) {
	worldInitial := func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}
	for _, op := range []string{"claim", "getCurrentMonthRank", "getLastMonthRank", "getTotalRank", "getCurrentMonthRankRewards", "getLastMonthRankRewards", "claimLastMonthRank", "getGroupUnions", "kiss", "celebrationEnter", "celebrationSettlement", "congratulate", "redEnvelopeBuy", "redEnvelope", "redEnvelopeGet", "redEnvelopeReceive", "redEnvelopeCount", "redEnvelopeFilter"} {
		reg.Register("unionHonor", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid union honor arguments")}, nil
			}
			obj, err := message.Object(q.Data)
			if q.Data == nil {
				obj = map[string]any{}
				err = nil
			}
			if err != nil {
				return bad()
			}
			fields := []string{}
			switch op {
			case "claim":
				fields = []string{"type", "tid"}
			case "celebrationEnter", "celebrationSettlement":
				fields = []string{"unionId"}
			case "congratulate":
				fields = []string{"unionId", "greetingIndex"}
			case "redEnvelopeBuy":
				fields = []string{"tid"}
			case "redEnvelope":
				fields = []string{"unionId", "tid", "index"}
			case "redEnvelopeGet", "redEnvelopeReceive":
				fields = []string{"unionId", "id"}
			case "redEnvelopeCount":
				fields = []string{"unionId", "tid"}
			case "redEnvelopeFilter":
				fields = []string{"unionRedEnvelope"}
			}
			if len(obj) != len(fields) {
				return bad()
			}
			args := map[string]int64{}
			filter := map[int64][]int64{}
			for _, key := range fields {
				if key == "unionRedEnvelope" {
					raw, err := message.Object(obj[key])
					if err != nil || len(raw) > 200 {
						return bad()
					}
					for key, list := range raw {
						gid, err := strconv.ParseInt(key, 10, 64)
						if err != nil || gid <= 0 {
							return bad()
						}
						ids, err := integers(list)
						if err != nil || len(ids) > 1000 {
							return bad()
						}
						for _, id := range ids {
							if id <= 0 {
								return bad()
							}
						}
						filter[gid] = ids
					}
					continue
				}
				v, ok := message.Integer(obj[key])
				if !ok || v < 0 || v > 9007199254740991 {
					return bad()
				}
				if key != "index" && key != "greetingIndex" && key != "tid" && v == 0 {
					return bad()
				}
				args[key] = v
			}
			if op == "claim" && (args["type"] != 1 || args["tid"] <= 0) {
				return bad()
			}
			var data, push any
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: worldInitial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				index := args["index"]
				if op == "congratulate" {
					index = args["greetingIndex"]
				}
				data, err = m.Context.Engine.UnionHonorAction(roles[world], actor, op, args["type"], args["tid"], args["unionId"], args["id"], index, filter)
				if err != nil {
					return err
				}
				push, err = m.Context.Engine.UnionHonorCelebrationPush(roles[world], actor)
				if err != nil {
					return err
				}
				return m.Context.Engine.Sync(actor)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			pushes := []proto.Push{{Sequence: -3, OpCode: 611251, Data: push}}
			var broadcastPacket *gameplay.HonorPacket
			if obj, ok := data.(map[string]any); ok {
				if packet, ok := obj["redEnvelope"].(*gameplay.HonorPacket); ok && (op == "redEnvelopeBuy" || op == "redEnvelopeReceive") {
					notice := map[string]any{"unionId": packet.UnionID, "redEnvelope": packet}
					pushes = append(pushes, proto.Push{Sequence: -3, OpCode: 611252, Data: notice})
					broadcastPacket = packet
				}
			}
			if op == "redEnvelopeBuy" || op == "redEnvelopeReceive" || op == "congratulate" {
				notices, err := m.Context.Engine.UnionHonorNotices(roles[world], broadcastPacket)
				if err != nil {
					return message.Result{}, err
				}
				for _, n := range notices {
					if n.Account != s.Account {
						m.Context.Enqueue(n.Account, proto.Push{Sequence: -3, OpCode: int(n.OpCode), Data: n.Data})
					}
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
