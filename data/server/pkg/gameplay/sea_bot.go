package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
)

// Local daily NPC voyages are shared by the actual server. Negative RobotId is the
// original client's explicit NPC identity; no player role/account is created.
type seaBotState struct {
	Attempts                map[int64]int64
	Day, PlayerID, ServerID int64
	Name                    string
	Ship                    *SeaShip
	Giants                  []map[string]any
}

func IsSeaBotUUID(uuid string) bool { return strings.HasPrefix(uuid, "sea-bot-") }
func (e *Engine) seaBotRead(shared, r *storage.Role, uuid string) (seaBotState, error) {
	s, err := readPrivate[seaBotState](shared, "sea-bot:v1")
	if err != nil {
		return s, err
	}
	if Get(r, Key(2004, 6141)) == 0 || Get(r, 6309) == 0 || s.Day != (e.Sec()+28800)/86400 || s.ServerID != Get(r, 1061) || s.Ship == nil || s.Ship.UUID != uuid || s.Ship.EndTime <= e.Sec()*1000 {
		return s, Deny("NPC voyage expired or unavailable")
	}
	return s, nil
}
func (e *Engine) seaBotMatch(s seaBotState) *SeaMatch {
	ship := s.Ship
	giants, _ := ship.FightTeamInfo["giant"].(string)
	return &SeaMatch{UUID: ship.UUID, PlayerID: s.PlayerID, ServerID: s.ServerID, ShipID: ship.ShipID, ShipRewardID: ship.ShipRewardID, EndTime: ship.EndTime, TeamType: ship.TeamType, BattleNum: ship.BattleNum, Giant: giants, AwardData: ship.AwardData, BotName: s.Name}
}
func (e *Engine) SeaBotMatch(shared, r *storage.Role) (*SeaMatch, error) {
	if Get(r, Key(2004, 6141)) == 0 || Get(r, 6309) == 0 {
		return nil, nil
	}
	day := (e.Sec() + 28800) / 86400
	s, err := readPrivate[seaBotState](shared, "sea-bot:v1")
	if err != nil {
		return nil, err
	}
	if s.Day != day || s.Ship == nil {
		rows := e.Config.Tables["ClimbRank"]
		if len(rows) == 0 {
			return nil, Deny("NPC army configuration missing")
		}
		row := rows[0]
		ids := row.A("giant_list")
		if len(ids) == 0 || row.N("rank") <= 0 {
			return nil, Deny("invalid NPC army")
		}
		ship, err := e.seaShipFromReward(r, 1, e.Config.Get("SeaTradeShipReward", 1))
		if err != nil {
			return nil, err
		}
		s = seaBotState{Day: day, PlayerID: -(row.N("rank")*1000 + 1), ServerID: Get(r, 1061), Name: "海上小霸王", Ship: ship, Giants: []map[string]any{}}
		text := []string{}
		for i, v := range ids {
			tid := gameconfig.Number(v)
			g, er := e.combatGiant(&storage.Role{Attributes: map[string]any{}}, tid, int64(i+1))
			if er != nil {
				return nil, er
			}
			g.Attack = max(1, row.N("power")/int64(len(ids))/10)
			g.HP = g.Attack * 10
			g.MaxHP = g.HP
			ship.Team.Attack += g.Attack
			ship.Team.HP += g.HP
			skin, star, lv := tid*100+1, int64(1), int64(1)
			for field, p := range map[string]*int64{"skins": &skin, "stars": &star, "levels": &lv} {
				a := row.A(field)
				if i < len(a) {
					*p = gameconfig.Number(a[i])
				}
			}
			power := row.N("power") / int64(len(ids))
			if i == 0 {
				power += row.N("power") % int64(len(ids))
			}
			g.Skin = skin
			g.Power = power
			ship.Team.Giants = append(ship.Team.Giants, g)
			s.Giants = append(s.Giants, map[string]any{"tid": tid, "skin": skin, "star": star, "lv": lv, "power": power})
			text = append(text, fmt.Sprint(tid))
		}
		ship.UUID = fmt.Sprintf("sea-bot-%d-%d", s.ServerID, day)
		ship.StartTime = e.Sec() * 1000
		ship.EndTime = min(e.Sec()+e.Config.Get("SeaTradeShip", ship.ShipID).N("time"), (day+1)*86400-28800) * 1000
		ship.TeamType = 5
		ship.Power = row.N("power")
		ship.Robbers = map[int64]int64{}
		ship.FightTeamInfo = map[string]any{"giant": strings.Join(text, ";")}
		if err = writePrivate(shared, "sea-bot:v1", s); err != nil {
			return nil, err
		}
	}
	if s.ServerID != Get(r, 1061) || s.Ship.EndTime <= e.Sec()*1000 || s.Ship.BattleNum >= e.Config.Get("SeaTradeShip", s.Ship.ShipID).N("robTimes") {
		return nil, nil
	}
	return e.seaBotMatch(s), nil
}
func (e *Engine) SeaBotInfo(shared, r *storage.Role, uuid string) (any, error) {
	s, err := e.seaBotRead(shared, r, uuid)
	if err != nil {
		return nil, err
	}
	return map[string]any{"giants": s.Giants, "power": s.Ship.Power}, nil
}
func (e *Engine) SeaBotRecord(shared, r *storage.Role, uuid string) (any, error) {
	s, err := e.seaBotRead(shared, r, uuid)
	if err != nil {
		return nil, err
	}
	return map[string]any{"matchInfo": e.seaBotMatch(s)}, nil
}
func (e *Engine) SeaBotFight(shared, r *storage.Role, args gameconfig.Row) (any, error) {
	uuid, _ := args["uuid"].(string)
	s, err := e.seaBotRead(shared, r, uuid)
	if err != nil {
		return nil, err
	}
	if args.N("targetPlayerId") != s.PlayerID || args.N("teamType") != s.Ship.TeamType || args.N("unionId") != 0 || args.N("revengeBattleTime") != 0 {
		return nil, Deny("NPC opponent identity mismatch")
	}
	e.SeaDaily(r)
	if Get(r, 2309) >= e.Config.Constants.N("SEA_TRADE_ROB_COUNT") || e.Sec()*1000 < Get(r, 9309)+e.Config.Constants.N("SEA_TRADE_NO_FIGHT_FLEET_TIME_FOR_WIN")*1000 {
		return nil, Deny("sea daily quota or cooldown")
	}
	ship := s.Ship
	def := e.Config.Get("SeaTradeShip", ship.ShipID)
	if ship.BattleNum >= def.N("robTimes") || ship.Robbers[r.ID] >= def.N("robTimesByOne") {
		return nil, Deny("NPC cargo robbery limit")
	}
	own, _, err := e.configuredGiantListTeams(r, e.Config.Tables["ClimbRank"][0])
	if err != nil {
		return nil, err
	}
	state(r)["sea:bot-attempt"]++
	if s.Attempts == nil {
		s.Attempts = map[int64]int64{}
	}
	s.Attempts[r.ID]++
	result, err := battle.Run(e.Config, own, ship.Team, r.ID^s.Day^state(r)["sea:bot-attempt"])
	if err != nil {
		return nil, err
	}
	award := NewAward()
	if result.Win {
		choices := []gameconfig.Row{}
		for i, c := range ship.Cargo {
			row := e.Config.Get("SeaTradeReward", c.RewardID)
			if c.Remaining > 0 && c.Hits < row.N("robTimes") && c.Robbed < row.N("robMaxNum") && row.N("robNum") > 0 {
				choices = append(choices, gameconfig.Row{"index": int64(i), "weight": row.N("robWeight")})
			}
		}
		pick, er := weightedSea(choices)
		if er != nil {
			return nil, er
		}
		c := &ship.Cargo[pick.N("index")]
		row := e.Config.Get("SeaTradeReward", c.RewardID)
		n := min(c.Remaining, row.N("robNum"), row.N("robMaxNum")-c.Robbed)
		if er = e.Grant(r, award, row.N("type"), n); er != nil {
			return nil, er
		}
		c.Remaining -= n
		c.Robbed += n
		c.Hits++
		found := false
		for i, id := range ship.AwardData.IDs {
			if id == Key(13005, row.N("type")) {
				if ship.AwardData.Counts[i] < n {
					return nil, Deny("NPC cargo mismatch")
				}
				ship.AwardData.Counts[i] -= n
				found = true
				break
			}
		}
		if !found {
			return nil, Deny("NPC cargo missing")
		}
		ship.BattleNum++
		ship.Robbers[r.ID]++
	}
	r.Set(2309, Get(r, 2309)+1)
	r.Set(9309, e.Sec()*1000)
	st, err := seaState(r)
	if err != nil {
		return nil, err
	}
	power := int64(0)
	for _, g := range own.Giants {
		power += Get(r, Key(52099, g.Tid))
	}
	st.Battles = append(st.Battles, SeaBattle{UUID: uuid, Attacker: r.ID, Defender: s.PlayerID, AttackerPower: power, DefenderPower: ship.Power, BattleTime: e.Sec() * 1000, AwardData: award, FightMeCount: s.Attempts[r.ID], Win: result.Win, Result: result, BotName: s.Name})
	limit := e.Config.Constants.N("SEA_TRADE_RECORD_MAX")
	if limit <= 0 {
		limit = 20
	}
	if len(st.Battles) > int(limit) {
		st.Battles = st.Battles[len(st.Battles)-int(limit):]
	}
	if err = writePrivate(r, "seaTrade", st); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "sea-bot:v1", s); err != nil {
		return nil, err
	}
	return map[string]any{"fightResult": result, "awardData": award}, nil
}
