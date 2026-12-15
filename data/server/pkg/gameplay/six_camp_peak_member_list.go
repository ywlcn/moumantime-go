package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SixCampPeakMemberList(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	out, err := e.SixCampPeakMemberRank(shared, actor, players, args)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.Guilds[args.N("unionId")]
	list := []any{}
	var power int64
	for _, raw := range out.(map[string]any)["infoList"].([]any) {
		row := gameconfig.Row(raw.(map[string]any))
		id := row.N("playerId")
		pos := int64(2)
		if id == g.Leader {
			pos = 1
		}
		r := players[g.Members[id].Account]
		if r == nil || r.ID != id {
			return nil, ErrUnionParticipants
		}
		for _, kind := range e.Config.Tables["SoldierType"] {
			n := max(int64(0), Get(r, Key(55099, kind.N("tid"))))
			if n > 9007199254740991-power {
				return nil, Deny("peak member power overflow")
			}
			power += n
		}
		list = append(list, map[string]any{"roleId": id, "position": pos, "score": row.N("score"), "fameId": int64(0)})
	}
	return map[string]any{"memberList": list, "unionId": g.ID, "unionName": g.Name, "lv": max(int64(1), g.Level), "exp": g.Exp, "flag": g.Flag, "totalFightValue": power}, nil
}
