package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerActivityRankList(reg *message.Registry, worlds ...string) {
	world := unionAccount
	if len(worlds) > 0 {
		world = worlds[0]
	}
	reg.Register("rank", "list", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) < 2 || len(obj) > 3 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid activity rank request")}, nil
		}
		id, validID := message.Integer(obj["activityId"])
		tid, validTid := message.Integer(obj["rankType"])
		partition := int64(0)
		if raw, ok := obj["bigRankType"]; ok && raw != nil {
			var valid bool
			partition, valid = message.Integer(raw)
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid activity rank partition")}, nil
			}
		}
		for key := range obj {
			if key != "activityId" && key != "rankType" && key != "bigRankType" {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected activity rank field")}, nil
			}
		}
		if !validID || !validTid || id <= 0 || tid <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid activity rank fields")}, nil
		}
		if id == 814 && tid == 1205 {
			return m.joyLifeRankRequest(s, q, world, "list")
		}
		if id == 865 {
			return m.evergrandeRank(s, q, "list")
		}
		if _, ok := gameplay.SixCampVariant(id); ok {
			return m.sixCampCatalogRequest(world, s, q, "list")
		}
		if id == 863 || id == 867 {
			return m.explorationRank(s, q, "list")
		}
		if id == 866 && partition == 0 {
			shared, er := m.Context.Store.LoadOrCreate(gameplay.FourSeaLocalWorld, func() *storage.Role {
				return &storage.Role{ID: 9000000001866, Account: gameplay.FourSeaLocalWorld, Attributes: map[string]any{}}
			})
			if er != nil {
				return message.Result{}, er
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.FourSeaRankDisplay(shared, r, tid) })
		}

		if id == 820 {
			return m.unionAreaWarBuildTransaction(s, q, world, id, nil, tid, partition)
		}
		if id == 819 {
			return m.wonderlandRankRequest(s, q, world, tid, partition)
		}
		if id == 818 {
			return m.chaosFinalRankRequest(s, q, world, tid, partition, false)
		}
		if id == 815 {
			return m.sixCampPeakBattleRequest(world, s, q, "peakRankList", gameconfig.Row{"activityId": id, "rankType": tid, "bigRankType": partition})
		}
		if id == 813 {
			return m.yanFireRankList(s, q, world, tid, partition)
		}
		if id == 817 && tid == 1205 {
			return m.skyRepairBattleRank(s, q, world, "list")
		}
		if id == 817 {
			return m.skyRepairRank(s, q, tid, partition, world)
		}
		if id == 816 && tid == 1205 {
			return m.civilBattleRank(s, q, world, "list")
		}
		if id == 816 {
			return m.civilizationRank(s, q, tid, partition, world)
		}
		if id == 805 {
			return m.skyBattleRanking(s, q, world, "list")
		}
		if id == gameplay.SixCampActivityID {
			var data any
			_, err := m.sixCampWorldTransaction(world, s.Account, true, map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("six camp rank role ownership mismatch")
				}
				var er error
				data, er = m.Context.Engine.SixCampActivityRankList(rs[world], rs[s.Account], rs, tid, partition)
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
		}
		if id == gameplay.JoyLifeActivityID && tid == 1201 {
			return m.joyLifePowerRequest(s, q, world, false, partition)
		}
		// Special settlement-backed paths above keep their authoritative reads.
		// Only the generic personal display below opts into the short snapshot.
		readRanks := func() ([]*storage.Role, error) {
			return []*storage.Role{}, nil
		}
		if id != gameplay.JoyLifeActivityID {
			readRanks = func() ([]*storage.Role, error) {
				if id == gameplay.PetFightActivityID {
					return m.Context.Store.DisplayRankingProjection(storage.RankingProjection{Attributes: []string{"1061", "3115", "97502004"}, State: []string{"petFight:period"}})
				}
				return m.Context.Store.DisplayRankingProjection(m.Context.Engine.ActivityRankingProjection(id))
			}
		}
		roles, err := readRanks()
		if err != nil {
			return message.Result{}, err
		}
		if id == gameplay.JoyLifeActivityID {
			shared, er := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			})
			if er != nil {
				return message.Result{}, er
			}
			if tid == 1202 || tid == 1205 {
				return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.JoyLifeAuxRank(shared, r, tid, partition) })
			}
			actor, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if er != nil {
				return message.Result{}, er
			}
			accounts, er := m.Context.Engine.JoyLifeMountAccounts(shared, gameplay.Get(actor, 1061))
			if er != nil {
				return message.Result{}, er
			}
			for start := 0; start < len(accounts); start += 100 {
				batch, er := m.Context.Store.RolesByAccount(accounts[start:min(start+100, len(accounts))])
				if er != nil {
					return message.Result{}, er
				}
				for _, r := range batch {
					roles = append(roles, r)
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.JoyLifeFactionRank(shared, r, roles, tid, partition)
			})
		}
		if id == gameplay.RocketActivityID && partition == 0 {
			actor, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if er != nil {
				return message.Result{}, er
			}
			account := gameplay.RocketExploreWorldAccount(gameplay.Get(actor, 1061))
			shared, er := m.Context.Store.LoadOrCreate(account, func() *storage.Role { return gameplay.RocketExploreWorldInitial(account) })
			if er != nil {
				return message.Result{}, er
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.RocketRankList(r, roles, tid, shared) })
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			return m.Context.Engine.ActivityRankList(r, roles, id, tid, partition)
		})
	})
}
