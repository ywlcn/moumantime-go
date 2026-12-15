package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func songAutoList(raw any, zero bool) ([]int64, bool) {
	xs, ok := raw.([]any)
	if !ok || len(xs) > 100 {
		return nil, false
	}
	out := []int64{}
	for _, v := range xs {
		n, ok := message.Integer(v)
		if !ok || n < 0 || (!zero && n == 0) || n > 1000000 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

func (m *Module) registerSongAutoConfig(reg *message.Registry) {
	for _, op := range []string{"setAutoCityLine", "setAutoBuyGoods", "setAutoBuyCityAndGoods"} {
		reg.Register("songDynasty", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid song route fields")}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return refuse()
			}
			line, ok := message.Integer(obj["line"])
			if !ok || line < 1 || line > 1000000 {
				return refuse()
			}
			var cities []int64
			data := []gameplay.SongAutoCity{}
			switch op {
			case "setAutoCityLine":
				cities, ok = songAutoList(obj["cityList"], false)
				if !ok || len(obj) != 2 {
					return refuse()
				}
			case "setAutoBuyGoods":
				city, a := message.Integer(obj["city"])
				goods, b := songAutoList(obj["goods"], false)
				counts, c := songAutoList(obj["counts"], true)
				if !a || !b || !c || city <= 0 || city > 1000000 || len(obj) != 4 {
					return refuse()
				}
				data = append(data, gameplay.SongAutoCity{City: city, Goods: goods, Counts: counts})
			case "setAutoBuyCityAndGoods":
				rows, ok := obj["dataList"].([]any)
				if !ok || len(rows) > 100 || len(obj) != 2 {
					return refuse()
				}
				for _, raw := range rows {
					row, err := message.Object(raw)
					if err != nil || len(row) != 3 {
						return refuse()
					}
					city, a := message.Integer(row["city"])
					goods, b := songAutoList(row["buyList"], false)
					counts, c := songAutoList(row["countList"], true)
					if !a || !b || !c || city <= 0 || city > 1000000 {
						return refuse()
					}
					data = append(data, gameplay.SongAutoCity{City: city, Goods: goods, Counts: counts})
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return map[string]any{}, m.Context.Engine.SongAutoConfig(r, op, line, cities, data)
			})
		})
	}
}
