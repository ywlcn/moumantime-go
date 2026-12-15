package user

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
)

func (m *Module) luckCardLogin(actor *storage.Role) (*storage.Role, any, error) {
	empty := map[string]any{"awardLittlePeopleIdList": []int64{}, "groupAwardNumInfoList": []any{}, "cardList": []any{}, "awardCardIdList": []int64{}, "baoZhuNum": gameplay.Get(actor, gameplay.Key(13005, 128001)), "changeRecordRed": false, "privateChangeRed": false}
	if m.Context.Engine == nil || gameplay.Get(actor, gameplay.Key(2004, 5201)) == 0 {
		return actor, empty, nil
	}
	world := gameplay.LuckCardWorldAccount(gameplay.Get(actor, 1061))
	var data any
	rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { return gameplay.LuckCardWorldInitial(world) }, actor.Account: func() *storage.Role { return Initial(actor.Account) }}, func(rs map[string]*storage.Role) error {
		if err := m.Context.Engine.LuckCardProjectFromWorld(rs[world], rs[actor.Account]); err != nil {
			return err
		}
		v, err := m.Context.Engine.LuckCardSnapshot(rs[world], rs[actor.Account])
		if err != nil {
			return err
		}
		data = v
		if v == nil {
			data = empty
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return rs[actor.Account], data, nil
}
