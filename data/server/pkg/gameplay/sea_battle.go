package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SeaCargo struct {
	RewardID  int64
	Remaining int64
	Robbed    int64
	Hits      int64
}
type SeaBattle struct {
	BotName       string        `json:"botName,omitempty" msgpack:"botName,omitempty"`
	UUID          string        `json:"uuid" msgpack:"uuid"`
	Attacker      int64         `json:"attacker" msgpack:"attacker"`
	Defender      int64         `json:"defender" msgpack:"defender"`
	AttackerPower int64         `json:"attackerPower" msgpack:"attackerPower"`
	DefenderPower int64         `json:"defenderPower" msgpack:"defenderPower"`
	BattleTime    int64         `json:"battleTime" msgpack:"battleTime"`
	AwardData     *Award        `json:"awardData" msgpack:"awardData"`
	FightCount    int64         `json:"fightCount" msgpack:"fightCount"`
	FightMeCount  int64         `json:"fightMeCount" msgpack:"fightMeCount"`
	Win           bool          `json:"win" msgpack:"win"`
	Result        battle.Result `json:"result" msgpack:"-"`
}

// Caller locks both real roles and the shared directory in one transaction.
func (e *Engine) SeaFight(shared, r, target *storage.Role, args gameconfig.Row) (any, error) {
	if r.ID == target.ID || Get(r, 1061) != Get(target, 1061) || Get(r, Key(2004, 6141)) == 0 || Get(target, Key(2004, 6141)) == 0 {
		return nil, Deny("sea opponent unavailable")
	}
	if args.N("unionId") != 0 || args.N("revengeBattleTime") != 0 {
		return nil, Deny("special sea battle not available")
	}
	e.SeaDaily(r)
	if Get(r, 2309) >= e.Config.Constants.N("SEA_TRADE_ROB_COUNT") {
		return nil, Deny("sea robbery daily limit")
	}
	if e.Sec()*1000 < Get(r, 9309)+e.Config.Constants.N("SEA_TRADE_NO_FIGHT_FLEET_TIME_FOR_WIN")*1000 {
		return nil, Deny("sea battle cooldown")
	}
	s, err := seaState(target)
	if err != nil {
		return nil, err
	}
	uuid, _ := args["uuid"].(string)
	var ship *SeaShip
	for _, v := range s.Ships {
		if v.UUID == uuid && v.StartTime > 0 {
			ship = v
			break
		}
	}
	if ship == nil || ship.EndTime <= e.Sec()*1000 || ship.TeamType != args.N("teamType") {
		return nil, Deny("sea voyage expired or changed")
	}
	def := e.Config.Get("SeaTradeShip", ship.ShipID)
	if ship.BattleNum >= def.N("robTimes") || ship.Robbers[r.ID] >= def.N("robTimesByOne") {
		return nil, Deny("sea voyage robbery limit")
	}
	if len(ship.Cargo) == 0 {
		return nil, Deny("legacy voyage has no verifiable cargo snapshot")
	}
	if len(e.Config.Tables["ClimbRank"]) == 0 {
		return nil, Deny("missing combat config")
	}
	own, _, err := e.configuredGiantListTeams(r, e.Config.Tables["ClimbRank"][0])
	if err != nil {
		return nil, err
	}
	enemy := ship.Team
	enemy.Bonuses = ship.Bonuses
	if len(enemy.Giants) == 0 {
		return nil, Deny("missing defending snapshot")
	}
	state(r)["sea:fight-attempt"]++
	res, err := battle.Run(e.Config, own, enemy, r.ID^target.ID^state(r)["sea:fight-attempt"])
	if err != nil {
		return nil, err
	}
	award := NewAward()
	if res.Win {
		// Local compatibility: one weighted cargo entry per win, preserving the
		// original per-entry robNum/robMaxNum/robTimes and total quantity limits.
		choices := []gameconfig.Row{}
		for i, c := range ship.Cargo {
			row := e.Config.Get("SeaTradeReward", c.RewardID)
			if c.Remaining > 0 && c.Hits < row.N("robTimes") && c.Robbed < row.N("robMaxNum") && row.N("robNum") > 0 {
				choices = append(choices, gameconfig.Row{"index": int64(i), "weight": row.N("robWeight")})
			}
		}
		choice, er := weightedSea(choices)
		if er != nil {
			return nil, er
		}
		cargo := &ship.Cargo[choice.N("index")]
		row := e.Config.Get("SeaTradeReward", cargo.RewardID)
		n := min(cargo.Remaining, row.N("robNum"), row.N("robMaxNum")-cargo.Robbed)
		if er = e.Grant(r, award, row.N("type"), n); er != nil {
			return nil, er
		}
		cargo.Remaining -= n
		cargo.Robbed += n
		cargo.Hits++
		found := false
		for i, id := range ship.AwardData.IDs {
			if id == Key(13005, row.N("type")) {
				if ship.AwardData.Counts[i] < n {
					return nil, Deny("sea cargo mismatch")
				}
				ship.AwardData.Counts[i] -= n
				found = true
				break
			}
		}
		if !found {
			return nil, Deny("sea cargo missing")
		}
		ship.BattleNum++
		if ship.Robbers == nil {
			ship.Robbers = map[int64]int64{}
		}
		ship.Robbers[r.ID]++
	}
	r.Set(2309, Get(r, 2309)+1)
	r.Set(9309, e.Sec()*1000)
	attacking, err := seaState(r)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("sea:fights:%d", target.ID)
	state(r)[key]++
	count := state(r)[key]
	against := state(target)[fmt.Sprintf("sea:fights:%d", r.ID)]
	var attackPower int64
	for _, g := range own.Giants {
		attackPower += Get(r, Key(52099, g.Tid))
	}
	defendPower := ship.Power
	if defendPower == 0 {
		defendPower = enemy.HP + enemy.Attack
	} // legacy snapshots did not store display power
	record := SeaBattle{UUID: uuid, Attacker: r.ID, Defender: target.ID, AttackerPower: attackPower, DefenderPower: defendPower, BattleTime: e.Sec() * 1000, AwardData: award, FightCount: against, FightMeCount: count, Win: res.Win, Result: res}
	target.Set(6240, true)
	attacking.Battles = append(attacking.Battles, record)
	s.Battles = append(s.Battles, record)
	limit := int(e.Config.Constants.N("SEA_TRADE_RECORD_MAX"))
	if limit <= 0 {
		limit = 20
	}
	if len(attacking.Battles) > limit {
		attacking.Battles = attacking.Battles[len(attacking.Battles)-limit:]
	}
	if len(s.Battles) > limit {
		s.Battles = s.Battles[len(s.Battles)-limit:]
	}
	if err = writePrivate(target, "seaTrade", s); err != nil {
		return nil, err
	}
	if err = writePrivate(r, "seaTrade", attacking); err != nil {
		return nil, err
	}
	if _, err = e.SeaWorld(shared, target, "getShipInfo", nil); err != nil {
		return nil, err
	}
	return map[string]any{"fightResult": res, "awardData": award}, nil
}
