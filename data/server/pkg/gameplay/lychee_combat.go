package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

const LycheeCombatKey = "lychee:combat"

type LycheeEnemy struct {
	RoleID      int64 `json:"roleId" msgpack:"roleId"`
	SoldierType int64 `json:"soldierType" msgpack:"soldierType"`
}
type LycheeSupply struct {
	Round int64 `json:"round" msgpack:"round"`
	Index int64 `json:"index" msgpack:"index"`
}
type LycheeFightInfo struct {
	SoldierType     int64         `json:"soldierType" msgpack:"soldierType"`
	FightType       int64         `json:"fightType" msgpack:"fightType"`
	Energy          int64         `json:"energy" msgpack:"energy"`
	EnemyInfos      []LycheeEnemy `json:"enemyInfos" msgpack:"enemyInfos"`
	TargetUnionID   int64         `json:"targetUnionId" msgpack:"targetUnionId"`
	TargetUnionRank int64         `json:"targetUnionRank" msgpack:"targetUnionRank"`
	FightRoundCnt   int64         `json:"fightRoundCnt" msgpack:"fightRoundCnt"`
	FightBuySupply  bool          `json:"fightBuySupply" msgpack:"fightBuySupply"`
}
type LycheeCombatPlayer struct {
	Guerrilla  []int64         `json:"guerrillaCnt"`
	Raid       []int64         `json:"raidCnt"`
	Soldier    int64           `json:"soldierType"`
	Fight      LycheeFightInfo `json:"fightInfo"`
	Buy        []LycheeSupply  `json:"buy"`
	Wins       int64           `json:"wins"`
	Add        int64           `json:"add"`
	Dec        int64           `json:"dec"`
	Score      int64           `json:"score"`
	TotalScore int64           `json:"totalScore"`
	Reward     *Award          `json:"reward"`
}
type LycheeCombatRound struct {
	Start   int64                         `json:"start"`
	Players map[int64]*LycheeCombatPlayer `json:"players"`
	Cargo   map[int64]int64               `json:"cargo"`
}
type LycheeCombatWorld struct {
	Servers map[int64]*LycheeCombatRound `json:"servers"`
}

func ReadLycheeCombat(shared *storage.Role) (*LycheeCombatWorld, error) {
	v, err := readPrivate[*LycheeCombatWorld](shared, LycheeCombatKey)
	if v == nil {
		v = &LycheeCombatWorld{}
	}
	if v.Servers == nil {
		v.Servers = map[int64]*LycheeCombatRound{}
	}
	return v, err
}
func lycheeNewCombatPlayer() *LycheeCombatPlayer {
	return &LycheeCombatPlayer{Guerrilla: make([]int64, 4), Raid: make([]int64, 4), Fight: LycheeFightInfo{EnemyInfos: []LycheeEnemy{}, FightRoundCnt: 1}, Buy: []LycheeSupply{}, Reward: NewAward()}
}
func (e *Engine) LycheeCombatPlayerView(shared, actor *storage.Role, start int64) (map[string]any, error) {
	ledger, err := ReadLycheeCombat(shared)
	if err != nil {
		return nil, err
	}
	p := lycheeNewCombatPlayer()
	if rr := ledger.Servers[Get(actor, 1061)]; rr != nil && rr.Start == start {
		if saved := rr.Players[actor.ID]; saved != nil {
			p = saved
		}
	}
	return map[string]any{"guerrillaCnt": p.Guerrilla, "raidCnt": p.Raid, "fightInfo": p.Fight}, nil
}
func (e *Engine) LycheeCombatLine(shared *storage.Role, server, union, line, exp, start, now int64) (map[string]any, error) {
	out, err := e.LycheeBoostedRaceLine(shared, server, union, line, exp, start, now)
	if err != nil {
		return nil, err
	}
	ledger, err := ReadLycheeCombat(shared)
	if err != nil {
		return nil, err
	}
	if rr := ledger.Servers[server]; rr != nil && rr.Start == start-e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME") {
		out["leftLyChee"] = max(int64(0), out["leftLyChee"].(int64)+rr.Cargo[union])
	}
	return out, nil
}
func (e *Engine) lycheeSquadPower(r *storage.Role, kind int64) (int64, error) {
	var power int64
	for _, g := range e.Config.Tables["Giant"] {
		id := g.N("tid")
		if g.N("soldier_type") == kind && Get(r, Key(1022, id)) > 0 {
			v := Get(r, Key(52099, id))
			if v < 0 || power > 9007199254740991-v {
				return 0, Deny("lychee power overflow")
			}
			power += v
		}
	}
	return power, nil
}
func (e *Engine) lycheeStrongestSquad(r *storage.Role) (int64, int64, error) {
	var kind, power int64
	for i := int64(1); i <= 4; i++ {
		p, err := e.lycheeSquadPower(r, i)
		if err != nil {
			return 0, 0, err
		}
		if p > power {
			kind, power = i, p
		}
	}
	return kind, power, nil
}
func (e *Engine) lycheePreparation(exp int64) int64 {
	var best, prep int64
	for _, c := range e.Config.Tables["LycheeDonate"] {
		if c.N("exp") <= exp && c.N("lv") > best {
			best = c.N("lv")
			prep = c.N("preparation")
		}
	}
	return prep
}
func (e *Engine) LycheeCombatBackendConfigs() []any {
	return []any{map[string]any{"key": "CL_LYCHEE_WINNING_STREAK_REWARD", "value": "3-2147483647:101000=1,1000"}}
}

// Combat is a documented local deterministic strength/energy rule. It uses
// actual owned squads, actual opponents, carriage preparation and source counters.
func (e *Engine) LycheeCombat(shared, unions, actor *storage.Role, actual []*storage.Role, op string, args gameconfig.Row) (any, error) {
	view, err := e.LycheeRoom(shared, unions, actor, actual, "enter", gameconfig.Row{"index": int64(0), "enterFlag": false})
	if err != nil {
		return nil, err
	}
	base, err := e.LycheeBaseData(shared, unions, actor, actual)
	if err != nil {
		return nil, err
	}
	server := Get(actor, 1061)
	start := base.StageTimeList[base.Round-1] / 1000
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	world, err := ReadLycheeWorld(shared)
	if err != nil {
		return nil, err
	}
	season := world.Servers[server]
	rooms, err := ReadLycheeRooms(shared)
	if err != nil {
		return nil, err
	}
	room := rooms.Servers[server]
	ledger, err := ReadLycheeCombat(shared)
	if err != nil {
		return nil, err
	}
	round := ledger.Servers[server]
	if round == nil || round.Start != start {
		round = &LycheeCombatRound{Start: start, Players: map[int64]*LycheeCombatPlayer{}, Cargo: map[int64]int64{}}
		ledger.Servers[server] = round
	}
	if round.Players == nil {
		round.Players = map[int64]*LycheeCombatPlayer{}
	}
	if round.Cargo == nil {
		round.Cargo = map[int64]int64{}
	}
	p := round.Players[actor.ID]
	if p == nil {
		p = lycheeNewCombatPlayer()
		round.Players[actor.ID] = p
	}
	roles := map[int64]*storage.Role{}
	for _, r := range actual {
		roles[r.ID] = r
	}
	roles[actor.ID] = actor
	eligible := func(guild, id int64) bool {
		en := season.Entrants[guild]
		g := registry.Guilds[guild]
		if en == nil || g == nil || en.GroupIndex != base.GroupIndex {
			return false
		}
		m, ok := g.Members[id]
		if !ok || m.Joined <= 0 || m.Joined != en.Members[id] || m.Joined > season.StartSec+e.Config.Constants.N("LYCHEE_SIGNUP_TIME") {
			return false
		}
		r := roles[id]
		return r != nil && Get(r, 1061) == server
	}
	if op == "getEnergyBuyInfo" {
		id := args.N("playerId")
		g := registry.ForRole(id)
		if g == nil || !eligible(g.ID, id) {
			return nil, Deny("lychee energy player unavailable")
		}
		list := []LycheeSupply{}
		if target := round.Players[id]; target != nil {
			list = append(list, target.Buy...)
		}
		return map[string]any{"buyInfoList": list}, nil
	}
	if e.Sec() < start+e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME") || e.Sec() >= start+e.Config.Constants.N("LYCHEE_FIGHT_TIME") {
		return nil, Deny("lychee battle not active")
	}
	unionViews := view.(map[string]any)["unionInfoList"].([]any)
	byUnion := map[int64]map[string]any{}
	for _, raw := range unionViews {
		v := raw.(map[string]any)
		byUnion[v["unionId"].(int64)] = v
	}
	if byUnion[base.UnionID]["lineInfo"].(map[string]any)["endMs"].(int64) > 0 {
		return nil, Deny("lychee own carriage already arrived")
	}
	var result any
	switch op {
	case "matchEnemy":
		kind, target := args.N("soldierType"), args.N("targetUnionId")
		if kind < 1 || kind > 4 {
			return nil, Deny("invalid lychee soldier type")
		}
		power, er := e.lycheeSquadPower(actor, kind)
		if er != nil {
			return nil, er
		}
		if power <= 0 {
			return nil, Deny("no owned lychee squad")
		}
		if len(p.Fight.EnemyInfos) > 0 && p.Fight.Energy > 0 {
			return nil, Deny("lychee encounter already active")
		}
		candidates := []int64{}
		for id, v := range byUnion {
			if id == base.UnionID || target > 0 && id != target || v["lineInfo"].(map[string]any)["endMs"].(int64) > 0 {
				continue
			}
			g := registry.Guilds[id]
			for member := range g.Members {
				if eligible(id, member) {
					_, strength, er := e.lycheeStrongestSquad(roles[member])
					if er != nil {
						return nil, er
					}
					if strength > 0 {
						candidates = append(candidates, id)
						break
					}
				}
			}
		}
		if len(candidates) == 0 {
			return nil, Deny("no actual eligible lychee opponent")
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i] < candidates[j] })
		chosen := candidates[0]
		ordered := make([]int64, 0, len(byUnion))
		for id := range byUnion {
			ordered = append(ordered, id)
		}
		sort.Slice(ordered, func(i, j int) bool {
			a := byUnion[ordered[i]]["lineInfo"].(map[string]any)["leftLyChee"].(int64)
			b := byUnion[ordered[j]]["lineInfo"].(map[string]any)["leftLyChee"].(int64)
			if a == b {
				return ordered[i] < ordered[j]
			}
			return a > b
		})
		rank := int64(0)
		for i, id := range ordered {
			if id == chosen {
				rank = int64(i + 1)
			}
		}
		enemies := []LycheeEnemy{}
		for id := range registry.Guilds[chosen].Members {
			if eligible(chosen, id) {
				defType, power, er := e.lycheeStrongestSquad(roles[id])
				if er != nil {
					return nil, er
				}
				if power > 0 {
					enemies = append(enemies, LycheeEnemy{RoleID: id, SoldierType: defType})
				}
			}
		}
		sort.Slice(enemies, func(i, j int) bool { return enemies[i].RoleID < enemies[j].RoleID })
		if target == 0 {
			if p.Guerrilla[kind-1] >= e.Config.Constants.N("LYCHEE_INIT_GUERRILLA_COUNT") {
				return nil, Deny("lychee guerrilla attempts exhausted")
			}
			p.Guerrilla[kind-1]++
		} else {
			if p.Raid[kind-1] >= e.Config.Constants.N("LYCHEE_ATTACK_MAX") {
				return nil, Deny("lychee raid limit")
			}
			next := p.Raid[kind-1] + 1
			cost := int64(0)
			costConfig, ok := e.Config.Constants["LYCHEE_ATTACK_COST"].(string)
			if !ok {
				return nil, Deny("lychee raid cost missing")
			}
			for _, tier := range strings.Split(costConfig, "|") {
				parts := strings.Split(tier, "-")
				if len(parts) != 2 {
					return nil, Deny("lychee raid cost invalid")
				}
				n, er := strconv.ParseInt(parts[0], 10, 64)
				if er != nil {
					return nil, er
				}
				v, er := strconv.ParseInt(parts[1], 10, 64)
				if er != nil {
					return nil, er
				}
				if next >= n {
					cost = v
				}
			}
			if cost <= 0 {
				return nil, Deny("lychee raid cost missing")
			}
			if er := Spend(actor, 170006, cost); er != nil {
				return nil, er
			}
			p.Raid[kind-1]++
		}
		p.Soldier = kind
		fightType := int64(0)
		if target > 0 {
			fightType = 1
		}
		p.Fight = LycheeFightInfo{SoldierType: kind, FightType: fightType, Energy: 100, EnemyInfos: enemies, TargetUnionID: chosen, TargetUnionRank: rank, FightRoundCnt: 1}
		p.Buy = []LycheeSupply{}
		p.Wins = 0
		p.Add = 0
		p.Dec = 0
		p.Score = 0
		p.Reward = NewAward()
		result = map[string]any{"enemyUnionInfo": byUnion[chosen], "enemyList": enemies, "targetUnionRank": rank}
	case "buyReplenishment":
		idx := args.N("index")
		costs, values := e.Config.Constants.A("LYCHEE_SUPPLY_COST"), e.Config.Constants.A("LYCHEE_SUPPLY_VALUE")
		if idx < 1 || idx > int64(len(costs)) || idx > int64(len(values)) {
			return nil, Deny("invalid lychee supply")
		}
		if len(p.Fight.EnemyInfos) == 0 || p.Fight.Energy <= 0 || p.Fight.FightBuySupply {
			return nil, Deny("lychee supply requires unfilled active round")
		}
		if p.Fight.FightRoundCnt == 1 {
			values = e.Config.Constants.A("LYCHEE_FIRST_SUPPLY_VALUE")
		}
		if idx > int64(len(values)) {
			return nil, Deny("lychee supply configuration missing")
		}
		gain, cost := gameconfig.Number(values[idx-1]), gameconfig.Number(costs[idx-1])
		if gain <= 0 || cost < 0 {
			return nil, Deny("lychee supply configuration invalid")
		}
		if err = Spend(actor, e.Config.Constants.N("LYCHEE_SUPPLY_COST_ITEM"), cost); err != nil {
			return nil, err
		}
		p.Fight.Energy += gain
		p.Fight.FightBuySupply = true
		p.Buy = append(p.Buy, LycheeSupply{Round: p.Fight.FightRoundCnt, Index: idx})
		result = map[string]any{"energy": p.Fight.Energy}
	case "fight":
		target, kind := args.N("targetRoleId"), args.N("soldierType")
		if kind != p.Soldier || len(p.Fight.EnemyInfos) == 0 || p.Fight.Energy <= 0 {
			return nil, Deny("no active lychee encounter")
		}
		idx := -1
		var enemy LycheeEnemy
		for i, v := range p.Fight.EnemyInfos {
			if v.RoleID == target {
				idx = i
				enemy = v
				break
			}
		}
		if idx < 0 || !eligible(p.Fight.TargetUnionID, target) {
			return nil, Deny("lychee target not in encounter")
		}
		defender := roles[target]
		attack, er := e.lycheeSquadPower(actor, kind)
		if er != nil {
			return nil, er
		}
		defense, er := e.lycheeSquadPower(defender, enemy.SoldierType)
		if er != nil {
			return nil, er
		}
		if attack <= 0 || defense <= 0 {
			return nil, Deny("lychee combat squad changed")
		}
		ownCar, otherCar := room.Unions[base.UnionID], room.Unions[p.Fight.TargetUnionID]
		if ownCar == nil || otherCar == nil {
			return nil, Deny("lychee carriage unavailable")
		}
		otherView := byUnion[p.Fight.TargetUnionID]
		if otherView == nil || otherView["lineInfo"].(map[string]any)["endMs"].(int64) > 0 {
			return nil, Deny("lychee target carriage arrived")
		}
		atk := float64(attack) * (1 + float64(e.lycheePreparation(ownCar.Exp))/1000)
		def := float64(defense) * (1 + float64(e.lycheePreparation(otherCar.Exp))/1000)
		soldier := e.Config.Get("SoldierType", kind)
		if soldier.N("restrict_type") == enemy.SoldierType {
			atk *= 1 + float64(soldier.N("restrict_rate"))/1000
		}
		route := e.Config.Get("LycheeRoute", otherCar.LineID)
		def *= 1 + float64(route.N("defend_fight_add"))/1000
		win := atk*float64(p.Fight.Energy)/100 >= def
		add, dec, score := int64(0), int64(0), int64(0)
		award := NewAward()
		if win {
			loss := max(int64(1), int64(math.Ceil(def/atk*100)))
			p.Fight.Energy = max(int64(0), p.Fight.Energy-loss)
			dec = min(otherView["lineInfo"].(map[string]any)["leftLyChee"].(int64), int64(math.Ceil(float64(e.Config.Constants.N("LYCHEE_FIGHT_LOSS_LYCHEE_CNT"))*float64(max(int64(0), 1000-route.N("fight_loss_dec")))/1000)))
			add = min(dec, e.Config.Constants.N("LYCHEE_FIGHT_WIN_LYCHEE_CNT"))
			score = e.Config.Constants.N("LYCHEE_FIGHT_SCORE")
			round.Cargo[base.UnionID] += add
			round.Cargo[p.Fight.TargetUnionID] -= dec
			p.Wins++
			p.Add += add
			p.Dec += dec
			p.Score += score
			p.TotalScore += score
			p.Fight.EnemyInfos = append(p.Fight.EnemyInfos[:idx], p.Fight.EnemyInfos[idx+1:]...)
			if p.Wins >= e.Config.Constants.N("LYCHEE_WINNING_STREAK_COUNT") {
				if er = e.Grant(actor, award, 101000, 1); er != nil {
					return nil, er
				}
				if p.Reward == nil {
					p.Reward = NewAward()
				}
				if len(p.Reward.IDs) == 0 {
					p.Reward.IDs = append(p.Reward.IDs, award.IDs[0])
					p.Reward.Counts = append(p.Reward.Counts, 0)
				}
				p.Reward.Counts[0] += award.Counts[0]
			}
			p.Fight.FightRoundCnt++
		} else {
			p.Fight.Energy = 0
			p.Fight.EnemyInfos = []LycheeEnemy{}
		}
		if p.Fight.Energy == 0 {
			p.Fight.EnemyInfos = []LycheeEnemy{}
		}
		p.Fight.FightBuySupply = false
		if len(p.Fight.EnemyInfos) == 0 {
			p.Fight.FightRoundCnt = 1
		}
		result = map[string]any{"win": win, "fightInfo": p.Fight, "addCnt": add, "decCnt": dec, "addScore": score, "reward": award, "accWinTimes": p.Wins, "accAddCnt": p.Add, "accDecCnt": p.Dec, "accAddScore": p.Score, "accReward": p.Reward}
	default:
		return nil, Deny("unsupported lychee combat request")
	}
	if op == "fight" {
		if err = e.lycheeRecordFight(shared, unions, actor, start, base.UnionID, p.Fight.TargetUnionID, result.(map[string]any)); err != nil {
			return nil, err
		}
	}
	return result, writePrivate(shared, LycheeCombatKey, ledger)
}
