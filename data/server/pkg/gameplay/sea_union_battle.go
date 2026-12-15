package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

func seaUnionLostShare(f *SeaUnionFleet, id int64) *Award {
	lost := NewAward()
	before, after := f.OriginalShares[id], f.Shares[id]
	if before == nil {
		return lost
	}
	remaining := map[int64]int64{}
	if after != nil {
		for i, key := range after.IDs {
			remaining[key] += after.Counts[i]
		}
	}
	for i, key := range before.IDs {
		if n := before.Counts[i] - remaining[key]; n > 0 {
			lost.IDs = append(lost.IDs, key)
			lost.Counts = append(lost.Counts, n)
		}
	}
	return lost
}

func (e *Engine) seaUnionSnapshot(f *SeaUnionFleet, role *storage.Role) error {
	if len(e.Config.Tables["ClimbRank"]) == 0 {
		return Deny("missing combat config")
	}
	own, _, err := e.configuredGiantListTeams(role, e.Config.Tables["ClimbRank"][0])
	if err != nil {
		return err
	}
	ids := []string{}
	for _, g := range own.Giants {
		ids = append(ids, fmt.Sprint(g.Tid))
	}
	f.CaptainDefense = own
	f.CaptainPassive = seaUnionPassiveFlags(own)
	f.CaptainBonuses, f.CaptainEnemyBonuses = own.Bonuses, own.EnemyBonuses
	f.CaptainGiant = strings.Join(ids, ";")
	f.CaptainPower = Get(role, 8099)
	if f.Guard == 0 || f.FellowType == 1 {
		f.Defense = own
		f.DefensePassive = seaUnionPassiveFlags(own)
		f.DefenseBonuses, f.DefenseEnemyBonuses = own.Bonuses, own.EnemyBonuses
		f.Giant = f.CaptainGiant
	}
	f.ServerID = Get(role, 1061)
	return nil
}

// Local fleet combat uses the captain's real appointed army snapshot. Each win
// removes one configured weighted cargo draw, then splits only remaining cargo.
func (e *Engine) SeaUnionFight(shared, unions, r, target *storage.Role, args gameconfig.Row) (any, error) {
	if r.ID == target.ID || Get(r, 1061) != Get(target, 1061) || Get(r, Key(2004, 6141)) == 0 || args.N("teamType") != 9 || args.N("revengeBattleTime") != 0 {
		return nil, Deny("invalid union sea combat")
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	guild := registry.Guilds[args.N("unionId")]
	if guild == nil {
		return nil, Deny("union disappeared")
	}
	if own := registry.ForRole(r.ID); own != nil && own.ID == guild.ID {
		return nil, Deny("cannot raid own union")
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil, err
	}
	uuid, _ := args["uuid"].(string)
	f := seaFleetByUUID(fleets, guild.ID, uuid)
	if f == nil || f.UUID != uuid || f.defenderID() != target.ID || f.ServerID != Get(r, 1061) {
		return nil, Deny("fleet defender changed")
	}
	if err = e.seaUnionDepart(f, guild); err != nil {
		return nil, err
	}
	if f.StartTime == 0 || f.EndTime <= e.Sec()*1000 || len(f.List) == 0 || len(f.Defense.Giants) == 0 {
		return nil, Deny("fleet not sailing with verified army")
	}
	e.SeaDaily(r)
	if Get(r, 2309) >= e.Config.Constants.N("SEA_TRADE_ROB_COUNT") {
		return nil, Deny("sea robbery daily limit")
	}
	if e.Sec()*1000 < Get(r, 9309)+e.Config.Constants.N("SEA_TRADE_NO_FIGHT_FLEET_TIME_FOR_WIN")*1000 || e.Sec()*1000 < f.LastBattleTime+e.Config.Constants.N("SEA_TRADE_FLEET_NO_FIGHT_TIME")*1000 {
		return nil, Deny("sea combat cooldown")
	}
	def := e.Config.Get("SeaTradeShip", f.List[0].ShipID)
	if f.BattleNum >= def.N("robTimes") || f.Robbers[r.ID] >= def.N("robTimesByOne") {
		return nil, Deny("fleet robbery limit")
	}
	own, _, err := e.configuredGiantListTeams(r, e.Config.Tables["ClimbRank"][0])
	if err != nil {
		return nil, err
	}
	state(r)["sea:fight-attempt"]++
	result, err := battle.Run(e.Config, own, f.Defense, r.ID^target.ID^state(r)["sea:fight-attempt"])
	if err != nil {
		return nil, err
	}
	award := NewAward()
	if result.Win {
		choices := []gameconfig.Row{}
		for i, slot := range f.List {
			for j, c := range slot.Cargo {
				row := e.Config.Get("SeaTradeReward", c.RewardID)
				if c.Remaining > 0 && c.Hits < row.N("robTimes") && c.Robbed < row.N("robMaxNum") && row.N("robNum") > 0 {
					choices = append(choices, gameconfig.Row{"slot": int64(i), "cargo": int64(j), "weight": row.N("robWeight")})
				}
			}
		}
		pick, err := weightedSea(choices)
		if err != nil {
			return nil, err
		}
		slot := f.List[pick.N("slot")]
		cargo := &slot.Cargo[pick.N("cargo")]
		row := e.Config.Get("SeaTradeReward", cargo.RewardID)
		n := min(cargo.Remaining, row.N("robNum"), row.N("robMaxNum")-cargo.Robbed)
		if err = e.Grant(r, award, row.N("type"), n); err != nil {
			return nil, err
		}
		cargo.Remaining -= n
		cargo.Robbed += n
		cargo.Hits++
		found := false
		for i, id := range slot.AwardData.IDs {
			if id == Key(13005, row.N("type")) {
				if slot.AwardData.Counts[i] < n {
					return nil, Deny("fleet cargo mismatch")
				}
				slot.AwardData.Counts[i] -= n
				found = true
				break
			}
		}
		if !found {
			return nil, Deny("fleet cargo missing")
		}
		f.BattleNum++
		if f.Robbers == nil {
			f.Robbers = map[int64]int64{}
		}
		f.Robbers[r.ID]++
		// Frozen real passengers retain their shares even if they later leave guild.
		f.Shares = map[int64]*Award{}
		for _, slot := range f.List {
			members := append([]int64{}, slot.Members...)
			sort.Slice(members, func(i, j int) bool { return members[i] < members[j] })
			for i, id := range members {
				a := NewAward()
				for j, key := range slot.AwardData.IDs {
					n := slot.AwardData.Counts[j] / int64(len(members))
					if int64(i) < slot.AwardData.Counts[j]%int64(len(members)) {
						n++
					}
					if n > 0 {
						a.IDs = append(a.IDs, key)
						a.Counts = append(a.Counts, n)
					}
				}
				seaUnionMergeShare(f.Shares, id, a)
			}
		}
	}
	r.Set(2309, Get(r, 2309)+1)
	r.Set(9309, e.Sec()*1000)
	f.LastBattleTime = e.Sec() * 1000
	key := fmt.Sprintf("sea:fights:%d", target.ID)
	state(r)[key]++
	record := SeaBattle{UUID: uuid, Attacker: r.ID, Defender: target.ID, AttackerPower: Get(r, 8099), DefenderPower: f.Power, BattleTime: e.Sec() * 1000, AwardData: award, FightMeCount: state(r)[key], Win: result.Win, Result: result}
	f.Battles = append(f.Battles, record)
	attacking, err := seaState(r)
	if err != nil {
		return nil, err
	}
	attacking.Battles = append(attacking.Battles, record)
	limit := max(1, int(e.Config.Constants.N("SEA_TRADE_RECORD_MAX")))
	if len(f.Battles) > limit {
		f.Battles = f.Battles[len(f.Battles)-limit:]
	}
	if len(attacking.Battles) > limit {
		attacking.Battles = attacking.Battles[len(attacking.Battles)-limit:]
	}
	if err = writePrivate(r, "seaTrade", attacking); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, seaUnionKey, fleets); err != nil {
		return nil, err
	}
	return map[string]any{"fightResult": result, "awardData": award}, nil
}

func seaUnionPassiveFlags(team battle.Team) []bool {
	flags := make([]bool, len(team.Skills))
	for i, skill := range team.Skills {
		flags[i] = skill.Passive
	}
	return flags
}
func seaUnionRestorePassives(team *battle.Team, flags []bool) {
	for i, value := range flags {
		if i < len(team.Skills) {
			team.Skills[i].Passive = value
		}
	}
}
