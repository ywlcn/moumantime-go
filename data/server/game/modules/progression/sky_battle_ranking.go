package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func skyBattleRankRequest(data any) bool {
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == 805
}
func (m *Module) skyBattleRanking(s *message.Session, q proto.Request, world, op string) (message.Result, error) {
	obj, err := message.Object(q.Data)
	if err != nil {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky rank request")}, nil
	}
	field := "rankTid"
	if op == "list" || op == "rankState" || op == "getCommonRankReward" {
		field = "rankType"
	}
	tid, ok := message.Integer(obj[field])
	zoneField := "param"
	if op == "list" {
		zoneField = "bigRankType"
	}
	zone, valid := gameplay.SkyBattleRankZone(obj[zoneField])
	for key := range obj {
		if key != "activityId" && key != field && key != zoneField && !(op == "getRank" && key == "count") {
			valid = false
		}
	}
	limit := int64(100)
	if op == "getRank" {
		if v, exists := obj["count"]; exists {
			n, good := message.Integer(v)
			if !good || n < 1 || n > 200 {
				valid = false
			} else {
				limit = n
			}
		}
	}
	if !ok || !valid {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky rank fields")}, nil
	}
	var data any
	roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("sky rank owner mismatch")
		}
		var er error
		data, er = m.Context.Engine.SkyBattleRank(rs[world], rs[s.Account], op, tid, zone)
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	if op == "getRank" {
		v := data.(map[string]any)
		rows := v["list"].([]map[string]any)
		if int64(len(rows)) > limit {
			v["list"] = rows[:limit]
		}
	}
	if op == "list" {
		msg := data.(map[string]any)["rankMsg"].(map[string]any)
		var list struct {
			RankInfo []map[string]any `json:"rankInfo"`
		}
		if err = json.Unmarshal([]byte(msg["rankList"].(string)), &list); err != nil {
			return message.Result{}, err
		}
		ids := []int64{}
		for _, row := range list.RankInfo {
			for _, raw := range row["members"].([]any) {
				ids = append(ids, gameconfig.Number(raw.(map[string]any)["playerId"]))
			}
		}
		profiles, er := m.Context.Store.RolesByID(ids)
		if er != nil {
			return message.Result{}, er
		}
		for _, row := range list.RankInfo {
			for _, raw := range row["members"].([]any) {
				member := raw.(map[string]any)
				r := profiles[gameconfig.Number(member["playerId"])]
				member["nickName"] = ""
				member["serverId"] = int64(0)
				if r != nil {
					member["nickName"], _ = r.Attributes["7001"].(string)
					member["serverId"] = gameplay.Get(r, 1061)
				}
			}
		}
		b, er := json.Marshal(list)
		if er != nil {
			return message.Result{}, er
		}
		msg["rankList"] = string(b)
	}
	res := proto.Response{Sequence: q.Sequence, Data: data}
	if op == "getRankReward" || op == "getCommonRankReward" {
		res.Changed, err = roles[s.Account].Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		m.Context.MarkChanged(s.Account)
	}
	return message.Result{Response: res}, nil
}
