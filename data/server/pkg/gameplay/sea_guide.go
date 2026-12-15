package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// The original EnemyShipInfo.setNpc uses ClimbRank.at(0), not rank 1.
// Its exact server combat attributes are unavailable: use the existing
// configured-robot model (10:1 HP/attack), with an actual battle outcome.
func (e *Engine) SeaGuideFight(r *storage.Role) (any, error) {
	if Get(r, Key(2004, 6141)) == 0 || Get(r, 6309) != 0 {
		return nil, Deny("sea tutorial unavailable")
	}
	rows := e.Config.Tables["ClimbRank"]
	if len(rows) == 0 {
		return nil, Deny("missing sea tutorial opponent")
	}
	own, enemy, err := e.configuredGiantListTeams(r, rows[0])
	if err != nil {
		return nil, err
	}
	state(r)["sea:guide-attempt"]++
	result, err := battle.Run(e.Config, own, enemy, r.ID^state(r)["sea:guide-attempt"])
	if err != nil {
		return nil, err
	}
	award := NewAward()
	if result.Win {
		for _, part := range strings.Split(fmt.Sprint(e.Config.Constants["SEA_TRADE_GUIDE_REWARD"]), "|") {
			pair := strings.Split(part, "=")
			if len(pair) != 2 {
				return nil, Deny("invalid sea tutorial reward")
			}
			id, er := strconv.ParseInt(pair[0], 10, 64)
			if er != nil {
				return nil, er
			}
			n, er := strconv.ParseInt(pair[1], 10, 64)
			if er != nil || n <= 0 {
				return nil, Deny("invalid sea tutorial reward amount")
			}
			if er = e.Grant(r, award, id, n); er != nil {
				return nil, er
			}
		}
		r.Set(6309, 1)
	}
	// The one-time tutorial is independent of the daily player robbery quota.
	return map[string]any{"fightResult": result, "awardData": award}, nil
}
