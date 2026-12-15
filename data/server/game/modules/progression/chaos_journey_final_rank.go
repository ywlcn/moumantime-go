package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyFinalRank(reg *message.Registry, world string) {
	reg.Register("chaosJourney", "worship", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		id, ok := message.Integer(obj["activityId"])
		if err != nil || !ok || id != 818 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos worship")}, nil
		}
		return m.chaosFinalRankRequest(s, q, world, 0, 0, true)
	})
}
func (m *Module) chaosFinalRankRequest(s *message.Session, q proto.Request, world string, kind, partition int64, worship bool, rewardOp ...string) (message.Result, error) {
	if !worship && kind == 2210 && len(rewardOp) == 0 {
		return m.chaosExploreRankRequest(s, q, world, partition)
	}
	var err error
	initWorld := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	initial := map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	retry := errors.New("chaos roster changed")
	for attempt := 0; attempt < 16; attempt++ {
		var accounts []string
		_, err = m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("chaos role mismatch")
			}
			var er error
			accounts, er = m.Context.Engine.ChaosFinalAccounts(rs[world], rs[s.Account])
			return er
		})
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		makers := map[string]func() *storage.Role{}
		for a, f := range initial {
			makers[a] = f
		}
		for _, a := range accounts {
			if _, exists := makers[a]; !exists {
				makers[a] = func() *storage.Role { return &storage.Role{Account: a, Attributes: map[string]any{}} }
			}
		}
		var out any
		committed, txErr := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("chaos role mismatch")
			}
			current, er := m.Context.Engine.ChaosFinalAccounts(rs[world], rs[s.Account])
			if er != nil {
				return er
			}
			for _, a := range current {
				if rs[a] != nil && (rs[a].ID <= 0 || rs[a].Account != a) {
					return gameplay.Deny("chaos actual participant unavailable")
				}
				if rs[a] == nil {
					return retry
				}
			}
			if len(rewardOp) > 0 {
				out, er = m.Context.Engine.ChaosRankReward(rs[world], rs[s.Account], rs, kind, rewardOp[0])
			} else if worship {
				out, er = m.Context.Engine.ChaosWorship(rs[world], rs[s.Account], rs)
			} else {
				out, er = m.Context.Engine.ChaosFinalRank(rs[world], rs[s.Account], rs, kind, partition)
			}
			return er
		})
		err = txErr
		if errors.Is(err, retry) {
			continue
		}
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		if err != nil {
			return message.Result{}, err
		}
		if worship || len(rewardOp) > 0 {
			m.Context.MarkChanged(s.Account)
		}
		changed, snapErr := committed[s.Account].Snapshot()
		if snapErr != nil {
			return message.Result{}, snapErr
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "chaos membership changed; retry")}, nil
}
