package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/proto"
)

func (m *Module) registerOtherCollections(reg *message.Registry) {
	for _, op := range []string{"getOtherMateInfo", "getOtherPetInfo", "getOtherAssistInfo", "getOtherPloyInfo", "getOtherHouseInfo", "getOtherWonderInfo", "getOtherCarInfo", "getOtherUserInfo", "getOtherBookInfo", "getOtherAstrologyInfo"} {
		op := op
		reg.Register("other", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 2 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid public collection request")}, nil
			}
			id, a := message.Integer(obj["roleId"])
			server, b := message.Integer(obj["serverId"])
			if !a || !b || id <= 0 || server <= 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid public role identity")}, nil
			}
			roles, err := m.Context.Store.RolesByID([]int64{id})
			if err != nil {
				return message.Result{}, err
			}
			r := roles[id]
			if !publicServerMatches(r, server) {
				return message.Result{Response: proto.Refuse(q.Sequence, "role not found on server")}, nil
			}
			if op == "getOtherBookInfo" {
				data, err := m.Context.Engine.PublicBooks(r)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
			}
			if op == "getOtherUserInfo" {
				data, err := m.Context.Engine.PublicUserInfo(r)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
			}
			if op == "getOtherCarInfo" {
				data, err := m.Context.Engine.PublicCar(r)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
			}
			if op == "getOtherHouseInfo" {
				data, err := m.Context.Engine.PublicHouse(r)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
			}
			list := []any{}
			cfg := m.Context.Engine.Config
			if op == "getOtherAstrologyInfo" {
				for _, row := range cfg.Tables["Astrology"] {
					id := row.N("tid")
					if gameplay.Get(r, gameplay.Key(1320, id)) <= 0 {
						continue
					}
					level := gameplay.Get(r, gameplay.Key(2320, id))
					if level < 0 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid astrology step")}, nil
					}
					list = append(list, map[string]any{"tid": id, "stepLv": level})
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"astrologyInfoList": list}}}, nil
			}
			if op == "getOtherWonderInfo" {
				if r.ID != s.RoleID && gameplay.Get(r, 3008) != 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "wonder profile is private")}, nil
				}
				for _, row := range cfg.Tables["Wonder"] {
					id := row.N("tid")
					if gameplay.Get(r, gameplay.Key(16095, id)) > 0 {
						list = append(list, map[string]any{"tid": id})
					}
				}
			} else if op == "getOtherAssistInfo" {
				list, err = m.Context.Engine.PublicAssist(r)
				if err != nil {
					if gameplay.IsRefusal(err) {
						return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
					}
					return message.Result{}, err
				}
			} else if op == "getOtherPloyInfo" {
				for _, row := range cfg.Tables["Ploy"] {
					tid, slot := row.N("tid"), row.N("childType")
					if gameplay.Get(r, gameplay.Key(3122, slot)) != tid {
						continue
					}
					level := gameplay.Get(r, gameplay.Key(2122, slot))
					if level <= 0 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid equipped strategy level")}, nil
					}
					list = append(list, map[string]any{"ployTid": tid, "level": level})
				}
			} else if op == "getOtherMateInfo" {
				for _, row := range cfg.Tables["Mate"] {
					tid := row.N("tid")
					if gameplay.Get(r, gameplay.Key(1023, tid)) == 0 {
						continue
					}
					skin := gameplay.Get(r, gameplay.Key(3023, tid))
					if skin == 0 {
						skin = row.N("default_skin")
					}
					list = append(list, map[string]any{"tid": tid, "charm": gameplay.Get(r, gameplay.Key(2023, tid)), "skin": skin, "quality": max(gameplay.Get(r, gameplay.Key(5023, tid)), cfg.Get("Item", tid).N("quality")), "rare": cfg.Get("MateSkin", skin).B("is_rare")})
				}
			} else {
				for _, row := range cfg.Tables["Pet"] {
					tid := row.N("tid")
					if gameplay.Get(r, gameplay.Key(1071, tid)) == 0 {
						continue
					}
					list = append(list, map[string]any{"tid": tid, "lv": gameplay.Get(r, gameplay.Key(2071, tid)), "star": gameplay.Get(r, gameplay.Key(3071, tid)), "riseLv": gameplay.Get(r, gameplay.Key(32071, tid)), "evolveLv": gameplay.Get(r, gameplay.Key(33071, tid)), "inSlot": gameplay.Get(r, gameplay.Key(7071, tid)) > 0})
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: list}}, nil
		})
	}
}
