package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerYanFireScoreboard(reg *message.Registry) {
	m.registerYanFireScoreboardWorld(reg, unionAccount)
}
func (m *Module) registerYanFireScoreboardWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getDayScore", "getCampRank", "getTileScoreRank"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.yanFireRanking(s, q, world)
		})
	}
}
func (m *Module) yanFireRanking(s *message.Session, q proto.Request, world string) (message.Result, error) {
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire rank arguments")}, nil
	}
	obj, err := message.Object(q.Data)
	if err != nil {
		return bad()
	}
	id, ok := message.Integer(obj["activityId"])
	if !ok || id != 813 {
		return bad()
	}
	field := ""
	switch q.Operation {
	case "getDayScore":
		field = "campId"
	case "getCampRank":
		field = "round"
	case "getTileScoreRank":
		field = "tileTid"
	case "getRank", "getRankReward":
		field = "rankTid"
	case "rankState", "getCommonRankReward":
		field = "rankType"
	default:
		return bad()
	}
	value, ok := message.Integer(obj[field])
	if !ok || value < 1 || value > 9007199254740991 {
		return bad()
	}
	fields := 2
	if v, exists := obj["param"]; exists {
		fields++
		if v != nil {
			n, ok := message.Integer(v)
			if !ok || n != 0 {
				return bad()
			}
		}
	}
	if len(obj) != fields {
		return bad()
	}
	names := map[int64]string{}
	if q.Operation == "getDayScore" {
		shared, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
			return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
		})
		if err != nil {
			return message.Result{}, err
		}
		accounts, err := gameplay.YanFireSettlementAccounts(shared)
		if err != nil {
			return message.Result{}, err
		}
		for pid, account := range accounts {
			r, err := m.Context.Store.LoadOrCreate(account, func() *storage.Role { return m.Context.Initialize(account) })
			if err != nil {
				return message.Result{}, err
			}
			if r.ID == pid {
				names[pid], _ = r.Attributes["7001"].(string)
			}
		}
	}
	var data any
	var before gameplay.YanFireBattleVersion
	roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(r map[string]*storage.Role) error {
		actor := r[s.Account]
		if actor.ID != s.RoleID {
			return gameplay.Deny("rank actor ownership mismatch")
		}
		var err error
		before, err = gameplay.YanFireBattleRevision(r[world])
		if err != nil {
			return err
		}
		if q.Module == "activity" {
			data, err = m.Context.Engine.YanFireActivityRank(r[world], actor, q.Operation, id, value)
		} else {
			data, err = m.Context.Engine.YanFireScoreboardCommand(r[world], actor, q.Operation, id, value, value, value, names)
		}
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
	pushes, err := m.yanFireCurrentPushes(roles[world], s, before)
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
}
