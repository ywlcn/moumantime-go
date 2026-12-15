package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFiveHillLocal(reg *message.Registry) {
	for _, op := range []string{"enterAct", "enterMap", "roll", "executeEvent", "exit", "helpFogAssist", "buyPvpEnergy", "getWorshipReward", "revive"} {
		op := op
		reg.Register("fiveHill", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.fiveHillLocalRequest(s, q, op)
		})
	}
}

func (m *Module) fiveHillLocalRequest(s *message.Session, q proto.Request, op string) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	obj, err := message.Object(q.Data)
	if op == "exit" && q.Data == nil {
		obj, err = map[string]any{}, nil
	}
	if err != nil || !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("invalid five hill request")
	}
	args := gameconfig.Row{}
	for k, v := range obj {
		args[k] = v
		if n, ok := message.Integer(v); ok {
			args[k] = n
		}
	}
	if op == "exit" && len(obj) == 0 {
		args["activityId"] = gameplay.FiveHillActivityID
	}
	if op == "localAction" {
		actions, er := integers(obj["actionList"])
		if er != nil || len(actions) != 1 {
			return bad("invalid five hill action")
		}
		args["action"] = actions[0]
	}
	if args.N("activityId") != gameplay.FiveHillActivityID {
		return bad("invalid five hill activity")
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	server := gameplay.Get(actor, 1061)
	if actor.ID != s.RoleID || server <= 0 {
		return bad("five hill identity mismatch")
	}
	nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
	if err != nil {
		return message.Result{}, err
	}
	if stale {
		return bad("stale five hill request")
	}
	world := fmt.Sprintf("\x00system/five-hill/%d/%d", gameplay.FiveHillActivityID, server)
	var data any
	var detail any
	var notices []gameplay.FiveHillArenaNotice
	rows, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000863, Account: world, Attributes: map[string]any{}}
	}, unionAccount: unionInitial}, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID || gameplay.Get(r, 1061) != server {
			return gameplay.Deny("five hill identity changed")
		}
		var er error
		data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "fiveHill."+op, obj, func(c *storage.Role) (any, error) {
			if op == "enterAct" {
				out, settled, rankErr := m.Context.Engine.FiveHillSettledRankEntry(rs[world], rs[unionAccount], c)
				if settled {
					return out, rankErr
				}
			}
			if op == "buyMall" {
				out, buyNotices, buyErr := m.Context.Engine.FiveHillLocalGiftPurchase(rs[world], c, obj)
				if buyErr != nil {
					return nil, buyErr
				}
				notices = buyNotices
				detail, buyErr = m.Context.Engine.GenericActivityDetail(c, gameplay.FiveHillActivityID)
				return out, buyErr
			}
			if op == "enterAct" || op == "enterMap" {
				if joinErr := m.Context.Engine.FiveHillLocalJoin(rs[world], rs[unionAccount], c); joinErr != nil {
					return nil, joinErr
				}
			}
			out, runErr := m.Context.Engine.FiveHillLocal(rs[world], c, op, args)
			if runErr != nil {
				return nil, runErr
			}
			notices, runErr = gameplay.FiveHillLocalNotices(rs[world])
			return out, runErr
		})
		return er
	})
	if gameplay.IsRefusal(err) {
		return bad(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	changed, err := rows[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	for _, notice := range notices {
		m.Context.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: notice.Opcode, Data: notice.Data})
	}
	result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}
	if detail != nil {
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 1002, Data: map[string]any{"activityDataList": []any{detail}}})
		result.Pushes = appendActivityPlayerData(result.Pushes, detail)
	}
	return result, nil
}
