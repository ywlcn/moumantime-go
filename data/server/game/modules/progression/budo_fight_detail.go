package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBudoFightDetail(reg *message.Registry) {
	reg.Register("budo", "fightDetail", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 4 || !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
			return bad("invalid budo fight request")
		}
		id, iok := message.Integer(obj["activityId"])
		round, rok := message.Integer(obj["round"])
		session, sok := message.Integer(obj["session"])
		branch, err := message.Object(obj["branchInfo"])
		if err != nil || len(branch) != 2 {
			return bad("invalid budo branch")
		}
		area, aok := message.Integer(branch["areaId"])
		branchID, bok := message.Integer(branch["branchId"])
		valid := func(n int64) bool { return n > 0 && n <= 9007199254740991 }
		if !iok || !rok || !sok || !aok || !bok || id != gameplay.BudoActivityID || !valid(round) || !valid(session) || !valid(area) || !valid(branchID) {
			return bad("invalid budo fight selector")
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		server := gameplay.Get(actor, 1061)
		if actor.ID != s.RoleID || server <= 0 {
			return bad("budo role mismatch")
		}
		world := fmt.Sprintf("\x00system/budo/864/%d", server)
		archive, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
			return &storage.Role{ID: 9000000000864, Account: world, Attributes: map[string]any{}}
		})
		if err != nil {
			return message.Result{}, err
		}
		data, err := m.Context.Engine.BudoArchivedFight(archive, actor, id, area, branchID, round, session)
		if gameplay.IsRefusal(err) {
			return bad(err.Error())
		}
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
