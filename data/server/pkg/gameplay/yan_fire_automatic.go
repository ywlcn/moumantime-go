package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type YanFireAutomatic struct {
	Move, Summon map[int64]bool
	Goals        map[int64]int64
}

func yanFireAutomatic(p *YanFirePlayer) *YanFireAutomatic {
	if p.Automatic == nil {
		p.Automatic = &YanFireAutomatic{}
	}
	a := p.Automatic
	if a.Move == nil {
		a.Move = map[int64]bool{}
	}
	if a.Summon == nil {
		a.Summon = map[int64]bool{}
	}
	if a.Goals == nil {
		a.Goals = map[int64]int64{}
	}
	return a
}

// Local strict target contract: an actual reachable non-jungle battlefield city.
func (e *Engine) yanFireAutoPath(b *YanFireBattle, p *YanFirePlayer, target int64) ([]int64, error) {
	home := e.Config.Get("YanFireCamp", p.Camp).N("born_city")
	targetRow := e.Config.Get("YanFireCity", target)
	if targetRow == nil || target == home || targetRow.N("type") == 7 || targetRow.N("type") == 9 {
		return nil, Deny("invalid automatic strategic target")
	}
	queue := [][]int64{{home}}
	seen := map[int64]bool{home: true}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		last := path[len(path)-1]
		if last == target {
			return path, nil
		}
		next := []int64{}
		for _, raw := range e.Config.Get("YanFireCity", last).A("connect_city") {
			id, err := strconv.ParseInt(fmt.Sprint(raw), 10, 64)
			if err == nil {
				next = append(next, id)
			}
		}
		sort.Slice(next, func(i, j int) bool { return next[i] < next[j] })
		for _, id := range next {
			row := e.Config.Get("YanFireCity", id)
			tile := b.Tiles[id]
			if seen[id] || row == nil || tile == nil || row.N("type") == 7 || row.N("type") == 9 || (row.N("type") == 1 && tile.Camp != p.Camp) {
				continue
			}
			seen[id] = true
			queue = append(queue, append(append([]int64{}, path...), id))
		}
	}
	return nil, Deny("strategic target unreachable")
}
func (e *Engine) yanFireAutomaticStep(actor *storage.Role, b *YanFireBattle, p *YanFirePlayer) error {
	a := yanFireAutomatic(p)
	if p.Entered == 0 || e.Sec() < b.Period+34*3600 || e.Sec() >= b.Period+106*3600 {
		return nil
	}
	home := e.Config.Get("YanFireCamp", p.Camp).N("born_city")
	for kind := int64(1); kind <= 4; kind++ {
		team := p.Teams[kind]
		if team == nil || team.EndMS > 0 || team.FightTile > 0 {
			continue
		}
		if a.Summon[kind] && team.Count < p.Max[kind] {
			bank, err := e.yanFireSupplies(actor)
			if err != nil {
				return err
			}
			available := p.Reserve
			if bank.Enabled {
				available = min(p.ReserveCap, available+bank.Escrow*100)
			}
			n := min(p.Max[kind]-team.Count, available)
			if n > 0 {
				if err = e.yanFireSupplyDeficit(actor, p, n); err != nil {
					return err
				}
				p.Reserve -= n
				team.Count += n
			}
		}
		if a.Move[kind] && team.CurTile == home && team.Count > 0 && a.Goals[kind] > 0 {
			path, err := e.yanFireAutoPath(b, p, a.Goals[kind])
			if err != nil {
				return err
			}
			team.Path = path
			team.PreTile = home
			team.FinalTile = path[len(path)-1]
			team.StartMS = e.Sec() * 1000
			team.BeginMS = team.StartMS
			team.EndMS = team.StartMS + e.yanFireMoveDuration(p, int64(len(path)-1))
			team.ArriveMS = team.EndMS
		}
	}
	return nil
}
func yanFireAutomaticProject(actor *storage.Role, p *YanFirePlayer) {
	a := yanFireAutomatic(p)
	for kind := int64(1); kind <= 4; kind++ {
		actor.Set(Key(32195, kind), a.Move[kind])
		actor.Set(Key(44195, kind), a.Summon[kind])
	}
}
func (e *Engine) YanFireAutomaticCommand(shared, actor *storage.Role, op string, id, kind, target int64, enabled bool) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id, SkipAutomatic: true}); err != nil {
		return nil, err
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return nil, err
	}
	p := b.Players[actor.Account]
	if p == nil || p.Teams[kind] == nil || e.Sec() < b.Period+34*3600 || e.Sec() >= b.Period+106*3600 {
		return nil, Deny("automatic team control unavailable")
	}
	a := yanFireAutomatic(p)
	switch op {
	case "setAutoMove":
		a.Move[kind] = enabled
		if enabled {
			a.Summon[kind] = true
		}
	case "setAutoSummon":
		a.Summon[kind] = enabled
		if !enabled {
			a.Move[kind] = false
		}
	case "setStrategicObj":
		if _, err = e.yanFireAutoPath(b, p, target); err != nil {
			return nil, err
		}
		a.Goals[kind] = target
	default:
		return nil, Deny("unknown automatic command")
	}
	if err = e.yanFireAutomaticStep(actor, b, p); err != nil {
		return nil, err
	}
	yanFireAutomaticProject(actor, p)
	e.yanFireBattleProject(actor, p)
	if err = e.yanFireSuppliesProject(actor); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	return map[string]any{"myTeamList": yanFireTeams(p), "reserve": p.Reserve}, nil
}
