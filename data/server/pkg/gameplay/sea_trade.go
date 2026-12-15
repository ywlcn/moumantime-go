package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type SeaShip struct {
	Power         int64           `json:"powerSnapshot" msgpack:"-"`
	Cargo         []SeaCargo      `json:"cargo" msgpack:"-"`
	Robbers       map[int64]int64 `json:"robbers" msgpack:"-"`
	Team          battle.Team     `json:"teamSnapshot" msgpack:"-"`
	Bonuses       map[int64]int64 `json:"bonuses" msgpack:"-"`
	SlotID        int64           `json:"slotId" msgpack:"slotId"`
	ShipID        int64           `json:"shipId" msgpack:"shipId"`
	ShipRewardID  int64           `json:"shipRewardId" msgpack:"shipRewardId"`
	UUID          string          `json:"uuid" msgpack:"uuid"`
	TeamType      int64           `json:"teamType" msgpack:"teamType"`
	StartTime     int64           `json:"startTime" msgpack:"startTime"`
	EndTime       int64           `json:"endTime" msgpack:"endTime"`
	AwardData     *Award          `json:"awardData" msgpack:"awardData"`
	BattleNum     int64           `json:"battleNum" msgpack:"battleNum"`
	FightTeamInfo map[string]any  `json:"fightTeamInfo" msgpack:"fightTeamInfo"`
}
type SeaTradeState struct {
	Sequence int64
	Ships    map[int64]*SeaShip
	Records  []*SeaShip
	Battles  []SeaBattle
}

func seaState(r *storage.Role) (*SeaTradeState, error) {
	s, err := readPrivate[SeaTradeState](r, "seaTrade")
	if s.Ships == nil {
		s.Ships = map[int64]*SeaShip{}
	}
	if s.Records == nil {
		s.Records = []*SeaShip{}
	}
	if s.Battles == nil {
		s.Battles = []SeaBattle{}
	}
	return &s, err
}
func (e *Engine) SeaDaily(r *storage.Role) {
	day := (e.Sec() + 8*3600) / 86400
	if state(r)["sea:day"] != day {
		state(r)["sea:day"] = day
		for _, key := range []int64{1309, 2309, 3309, 5309, 13309} {
			r.Set(key, 0)
		}
		for _, slot := range e.Config.Tables["SeaTradeSlot"] {
			r.Set(Key(7309, slot.N("tid")), e.Config.Constants.N("SEA_TRADE_PER_FREE_REFRESH"))
		}
		state(r)["sea:refresh-remaining:v1"] = 1
	}
	// v42-v44 stored used counts; the client consumes remaining free refreshes.
	if state(r)["sea:refresh-remaining:v1"] == 0 {
		for _, slot := range e.Config.Tables["SeaTradeSlot"] {
			key := Key(7309, slot.N("tid"))
			r.Set(key, max(0, e.Config.Constants.N("SEA_TRADE_PER_FREE_REFRESH")-Get(r, key)))
		}
		state(r)["sea:refresh-remaining:v1"] = 1
	}
	if Get(r, Key(2004, 6141)) == 0 {
		return
	}
	for _, slot := range e.Config.Tables["SeaTradeSlot"] {
		ok, err := e.Check(r, slot["unlock_con"], 0)
		if err == nil && ok {
			r.Set(Key(4309, slot.N("tid")), 1)
		}
	}
}
func weightedSea(rows []gameconfig.Row) (gameconfig.Row, error) {
	var total int64
	for _, row := range rows {
		total += max(0, row.N("weight"))
	}
	v, err := randomBelow(total)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		v -= max(0, row.N("weight"))
		if v < 0 {
			return row, nil
		}
	}
	return nil, Deny("empty sea reward pool")
}

// Missing backend selection rules: weighted config rows, distinct bonus pools,
// and getTimes limits within one generated manifest. The manifest is durable.
func (e *Engine) newSeaShip(r *storage.Role, slot int64) (*SeaShip, error) {
	rows := []gameconfig.Row{}
	for _, row := range e.Config.Tables["SeaTradeShipReward"] {
		if row.N("ship") >= 1 && row.N("ship") <= 5 && row.N("type") == 0 && (row.N("shipSlot") == 0 || row.N("shipSlot") == slot) {
			rows = append(rows, row)
		}
	}
	row, err := weightedSea(rows)
	if err != nil {
		return nil, err
	}
	return e.seaShipFromReward(r, slot, row)
}

func (e *Engine) seaShipFromReward(r *storage.Role, slot int64, row gameconfig.Row) (*SeaShip, error) {
	nums := strings.Split(fmt.Sprint(row["num"]), "|")
	if len(nums) != len(row.A("reward")) {
		return nil, Deny("invalid sea reward counts")
	}
	bonusCounts, bonusWeights := row.A("bigReward"), row.A("bigRewardWeight")
	if len(bonusCounts) != len(bonusWeights) {
		return nil, Deny("invalid sea bonus weights")
	}
	var total int64
	for _, w := range bonusWeights {
		total += gameconfig.Number(w)
	}
	bonusCount := int64(0)
	if total > 0 {
		roll, er := randomBelow(total)
		if er != nil {
			return nil, er
		}
		for i, w := range bonusWeights {
			roll -= gameconfig.Number(w)
			if roll < 0 {
				bonusCount = gameconfig.Number(bonusCounts[i])
				break
			}
		}
	}
	bonusPools := []int{}
	for i, p := range row.A("reward") {
		if e.Config.Get("SeaTradeRewardPool", gameconfig.Number(p)).N("bigReward") == 1 {
			bonusPools = append(bonusPools, i)
		}
	}
	selected := map[int]bool{}
	for len(selected) < int(min(bonusCount, int64(len(bonusPools)))) {
		idx, er := randomBelow(int64(len(bonusPools)))
		if er != nil {
			return nil, er
		}
		selected[bonusPools[idx]] = true
	}
	items := map[int64]int64{}
	cargo := []SeaCargo{}
	used := map[int64]int64{}
	for i, raw := range row.A("reward") {
		pool := gameconfig.Number(raw)
		if e.Config.Get("SeaTradeRewardPool", pool).N("bigReward") == 1 && !selected[i] {
			continue
		}
		bounds := strings.Split(nums[i], ":")
		if len(bounds) != 2 {
			return nil, Deny("invalid sea draw range")
		}
		lo, er := strconv.ParseInt(bounds[0], 10, 64)
		if er != nil {
			return nil, er
		}
		hi, er := strconv.ParseInt(bounds[1], 10, 64)
		if er != nil || lo < 0 || hi < lo || hi > 100 {
			return nil, Deny("invalid sea draw count")
		}
		extra, er := randomBelow(hi - lo + 1)
		if er != nil {
			return nil, er
		}
		for n := int64(0); n < lo+extra; n++ {
			candidates := []gameconfig.Row{}
			day := e.ServerOpenDay(r)
			for _, reward := range e.Config.Tables["SeaTradeReward"] {
				if reward.N("pool") != pool || reward.N("unlockDay") > day || (reward.N("unlockDayMax") > 0 && reward.N("unlockDayMax") < day) || reward.N("unlockLv") > Get(r, 5001) {
					continue
				}
				if limit := reward.N("getTimes"); limit > 0 && used[reward.N("tid")] >= limit {
					continue
				}
				candidates = append(candidates, reward)
			}
			reward, er := weightedSea(candidates)
			if er != nil {
				return nil, er
			}
			used[reward.N("tid")]++
			items[reward.N("type")] += reward.N("num")
			cargo = append(cargo, SeaCargo{RewardID: reward.N("tid"), Remaining: reward.N("num")})
		}
	}
	a := NewAward()
	ids := []int64{}
	for id := range items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		a.IDs = append(a.IDs, Key(13005, id))
		a.Counts = append(a.Counts, items[id])
	}
	return &SeaShip{Cargo: cargo, SlotID: slot, ShipID: row.N("ship"), ShipRewardID: row.N("tid"), TeamType: slot + 4, AwardData: a, FightTeamInfo: map[string]any{"giant": ""}}, nil
}

func (e *Engine) SetSeaTeam(r *storage.Role, kind int64, slots, giants []int64) error {
	e.SeaDaily(r)
	if kind < 5 || kind > 8 || Get(r, Key(2004, 6141)) == 0 || Get(r, Key(4309, kind-4)) == 0 {
		return Deny("sea team locked")
	}
	if len(slots) == 0 || len(slots) != len(giants) || len(slots) > 25 {
		return Deny("invalid sea team")
	}
	s, err := seaState(r)
	if err != nil {
		return err
	}
	locked := map[int64]bool{}
	for _, ship := range s.Ships {
		if ship.StartTime > 0 && e.Sec()*1000 < ship.EndTime {
			if ship.TeamType == kind {
				return Deny("team is sailing")
			}
			for _, pos := range e.Config.Tables["GiantTeam"] {
				if pos.N("type") == ship.TeamType {
					locked[Get(r, Key(1024, pos.N("tid")))] = true
				}
			}
		}
	}
	final := map[int64]int64{}
	for _, pos := range e.Config.Tables["GiantTeam"] {
		if pos.N("type") == kind {
			final[pos.N("tid")] = Get(r, Key(1024, pos.N("tid")))
		}
	}
	seen := map[int64]bool{}
	for i, pos := range slots {
		if _, ok := final[pos]; !ok || seen[pos] {
			return Deny("invalid sea slot")
		}
		seen[pos] = true
		id := giants[i]
		if id < 0 || (id > 0 && (Get(r, Key(1022, id)) == 0 || e.Config.Get("Giant", id) == nil || locked[id])) {
			return Deny("giant unavailable for sailing")
		}
		final[pos] = id
	}
	seen = map[int64]bool{}
	for _, id := range final {
		if id == 0 {
			continue
		}
		if seen[id] {
			return Deny("duplicate sea giant")
		}
		seen[id] = true
	}
	for pos, id := range final {
		r.Set(Key(1024, pos), id)
	}
	return nil
}

func (e *Engine) SeaPersonal(r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 6141)) == 0 {
		return nil, Deny("sea trade locked")
	}
	e.SeaDaily(r)
	s, err := seaState(r)
	if err != nil {
		return nil, err
	}
	for _, slot := range e.Config.Tables["SeaTradeSlot"] {
		id := slot.N("tid")
		if s.Ships[id] == nil {
			s.Ships[id], err = e.newSeaShip(r, id)
			if err != nil {
				return nil, err
			}
		}
	}
	var out any = map[string]any{}
	switch op {
	case "getShipInfo", "getLoginInfo":
		list := []*SeaShip{}
		for _, slot := range e.Config.Tables["SeaTradeSlot"] {
			list = append(list, s.Ships[slot.N("tid")])
		}
		out = map[string]any{"list": list, "battleRecord": Get(r, 6240) != 0}
		if op == "getLoginInfo" {
			out = map[string]any{"shipInfo": out}
		}
	case "getTradeRecord":
		out = map[string]any{"list": s.Records}
	case "getBattleRecord":
		r.Set(6240, false)
		out = map[string]any{"battleList": s.Battles}
	case "refreshShip", "trade", "getReward":
		id := args.N("slotId")
		ship := s.Ships[id]
		if ship == nil || Get(r, Key(4309, id)) == 0 {
			return nil, Deny("sea slot locked")
		}
		switch op {
		case "refreshShip":
			if ship.StartTime > 0 {
				return nil, Deny("collect voyage before refreshing")
			}
			if Get(r, Key(7309, id)) <= 0 {
				if err = Spend(r, 171001, e.Config.Constants.N("SEA_TRADE_MY_REFRESH_COST")); err != nil {
					return nil, err
				}
			}
			next, er := e.newSeaShip(r, id)
			if er != nil {
				return nil, er
			}
			s.Ships[id] = next
			r.Set(Key(7309, id), max(0, Get(r, Key(7309, id))-1))
		case "trade":
			kind := args.N("teamType")
			if ship.StartTime > 0 || Get(r, 1309) >= e.Config.Constants.N("SEA_TRADE_DISPATCH_COUNT") {
				return nil, Deny("voyage unavailable")
			}
			if kind < 5 || kind > 8 || Get(r, Key(4309, kind-4)) == 0 {
				return nil, Deny("sea team locked")
			}
			positions, giants := []int64{}, []int64{}
			for _, pos := range e.Config.Tables["GiantTeam"] {
				if pos.N("type") == kind && Get(r, Key(1024, pos.N("tid"))) > 0 {
					positions = append(positions, pos.N("tid"))
					giants = append(giants, Get(r, Key(1024, pos.N("tid"))))
				}
			}
			if err = e.SetSeaTeam(r, kind, positions, giants); err != nil {
				return nil, err
			}
			text := []string{}
			team := battle.Team{RoleID: r.ID, Name: fmt.Sprint(r.Attributes["7001"]), Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
			ship.Power = 0
			for i, g := range giants {
				text = append(text, strconv.FormatInt(g, 10))
				unit, er := e.combatGiant(r, g, positions[i]%100)
				if er != nil {
					return nil, er
				}
				team.Giants = append(team.Giants, unit)
				team.HP += unit.HP
				team.Attack += unit.Attack
				ship.Power += Get(r, Key(52099, g))
			}
			if err = e.companionTeam(r, &team); err != nil {
				return nil, err
			}
			team.MaxHP = team.HP
			ship.Team = team
			ship.Bonuses = team.Bonuses
			s.Sequence++
			ship.UUID = fmt.Sprintf("%d-%d", r.ID, s.Sequence)
			ship.TeamType = kind
			ship.StartTime = e.Sec() * 1000
			ship.EndTime = ship.StartTime + e.Config.Get("SeaTradeShip", ship.ShipID).N("time")*1000
			ship.FightTeamInfo = map[string]any{"giant": strings.Join(text, ";")}
			r.Set(Key(16309, id), kind)
			r.Set(1309, Get(r, 1309)+1)
			out = map[string]any{"uuid": ship.UUID}
		case "getReward":
			if ship.StartTime <= 0 || e.Sec()*1000 < ship.EndTime {
				return nil, Deny("voyage not finished")
			}
			award := NewAward()
			for i, attr := range ship.AwardData.IDs {
				if err = e.Grant(r, award, attr/100000, ship.AwardData.Counts[i]); err != nil {
					return nil, err
				}
			}
			s.Records = append(s.Records, ship)
			if len(s.Records) > 20 {
				s.Records = s.Records[len(s.Records)-20:]
			}
			next, er := e.newSeaShip(r, id)
			if er != nil {
				return nil, er
			}
			s.Ships[id] = next
			battles := []SeaBattle{}
			for _, b := range s.Battles {
				if b.UUID == ship.UUID && b.Defender == r.ID && b.Win {
					battles = append(battles, b)
				}
			}
			out = map[string]any{"awardData": award, "battleList": battles}
		}
	default:
		return nil, Deny("unsupported personal sea operation")
	}
	return out, writePrivate(r, "seaTrade", s)
}
