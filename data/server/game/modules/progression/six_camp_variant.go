package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func sixCampVariantRequestID(q proto.Request) int64 {
	obj, _ := q.Data.(map[string]any)
	id, ok := message.Integer(obj["activityId"])
	if !ok {
		return 0
	}
	if _, ok := gameplay.SixCampVariant(id); ok {
		return id
	}
	return 0
}
func (m *Module) registerSixCampVariants(reg *message.Registry, world string) {
	for _, op := range []string{"getBorrowInfo", "getBorrowReward", "getSacrificeRank", "getFlyReward", "guanDuBackHome"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.sixCampVariantRequest(world, s, q)
		})
	}
}
func (m *Module) sixCampVariantRequest(world string, s *message.Session, q proto.Request) (message.Result, error) {
	if !s.Authenticated || s.RoleID <= 0 || s.Account == "" {
		return message.Result{Response: proto.Refuse(q.Sequence, "variant authenticated actor required")}, nil
	}
	fields := []string{"activityId"}
	op := q.Operation
	switch op {
	case "getGroupScoreList":
		fields = append(fields, "unionId")
	case "playerBaseData", "syncPower":
	case "getGroupList", "enter", "ping", "getBorrowInfo", "getBorrowReward", "getSacrificeRank", "getFlyReward":
		fields = append(fields, "floorId", "groupId")
	case "autoUseItem":
		fields = append(fields, "autoUseItem", "count")
	case "summon":
		fields = append(fields, "summonList")
	case "useCavalryItem":
		fields = append(fields, "useCount")
	case "move":
		fields = append(fields, "soldierType", "pathList", "homePathList")
	case "getTileInfo", "getTileDetail":
		fields = append(fields, "tileTid")
	case "tileTeamCount":
		fields = append(fields, "tileList")
	case "guanDuBackHome":
		fields = append(fields, "backHomeList")
	default:
		return message.Result{Response: proto.Refuse(q.Sequence, "variant operation unavailable")}, nil
	}
	obj, err := egyptRequest(q, fields...)
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid variant request")}, nil
	}
	if err != nil {
		return bad()
	}
	args := gameconfig.Row{}
	for _, k := range fields {
		v := obj[k]
		switch k {
		case "autoUseItem":
			b, ok := v.(bool)
			if !ok {
				return bad()
			}
			args[k] = b
		case "count":
			n, ok := message.Integer(v)
			if !ok || n != 0 {
				return bad()
			}
			args[k] = n
		case "summonList", "backHomeList":
			list, ok := v.([]any)
			if !ok || len(list) < 1 || len(list) > 32 {
				return bad()
			}
			out := []any{}
			for _, raw := range list {
				row, ok := raw.(map[string]any)
				if !ok || len(row) != 2 {
					return bad()
				}
				a, aok := message.Integer(row["soldierType"])
				b, bok := message.Integer(row["count"])
				if !aok || !bok || a < 1 || b < 0 || b > 9007199254740991 {
					return bad()
				}
				out = append(out, map[string]any{"soldierType": a, "count": b})
			}
			args[k] = out
		case "pathList", "homePathList", "tileList":
			ids, er := integers(v)
			if er != nil || len(ids) > 500 {
				return bad()
			}
			out := []any{}
			for _, id := range ids {
				if id < 1 {
					return bad()
				}
				out = append(out, id)
			}
			args[k] = out
		default:
			n, ok := message.Integer(v)
			if !ok || n < 1 || n > 9007199254740991 {
				return bad()
			}
			args[k] = n
		}
	}
	mutates := op == "getBorrowReward" || op == "getFlyReward" || op == "guanDuBackHome" || op == "move" || op == "summon" || op == "useCavalryItem" || op == "syncPower"
	nonce := ""
	if mutates {
		var stale bool
		nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
		if err != nil {
			return message.Result{}, err
		}
		if stale {
			return bad()
		}
	}
	var data any
	var conditions []any
	var broadcastCursor int64
	roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		var cursorErr error
		broadcastCursor, cursorErr = gameplay.SixCampBroadcastCursor(rs[world])
		if cursorErr != nil {
			return cursorErr
		}
		if rs[s.Account].ID != s.RoleID || rs[s.Account].Account != s.Account {
			return gameplay.Deny("variant owner changed")
		}
		observed := map[string]any{}
		if mutates {
			if er := m.Context.Engine.Sync(rs[s.Account]); er != nil {
				return er
			}
			for k, v := range rs[s.Account].Attributes {
				observed[k] = v
			}
		}
		run := func(r *storage.Role) (any, error) {
			return m.Context.Engine.SixCampVariantCommand(rs[world], r, op, args)
		}
		var er error
		if mutates {
			data, er = m.Context.Engine.LimitedReceipt(rs[s.Account], nonce, q.Sequence, "sixCamp."+op, args, run)
		} else {
			data, er = run(rs[s.Account])
		}
		if er != nil {
			return er
		}
		if mutates {
			if er = m.Context.Engine.Sync(rs[s.Account]); er != nil {
				return er
			}
			if er = m.Context.Engine.ObserveActivities(rs[s.Account], observed); er != nil {
				return er
			}
			conditions = m.Context.Engine.ActivityConditions(rs[s.Account])
		}
		return nil
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	recipients, err := gameplay.SixCampVariantBroadcastRecipients(roles[world], args.N("activityId"))
	if err != nil {
		return message.Result{}, err
	}
	for account, viewer := range recipients {
		notices, er := gameplay.SixCampCapturePushes(roles[world], viewer, broadcastCursor, world)
		if er != nil {
			return message.Result{}, er
		}
		for _, notice := range notices {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 10230005, SixCampActivityID: args.N("activityId"), Data: notice})
		}
	}
	changed, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	if op != "playerBaseData" && op != "getGroupList" {
		for _, code := range []int{10230001, 10230002, 10230008} {
			m.Context.Enqueue(s.Account, proto.Push{Sequence: -3, OpCode: code, SixCampActivityID: args.N("activityId"), Data: &gameplay.SixCampVariantPush{Engine: m.Context.Engine, World: world, Activity: args.N("activityId"), Viewer: s.RoleID, OpCode: code}})
		}
	}
	out := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}
	if mutates {
		out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": conditions}})
	}
	return out, nil
}
