package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type rocketExplorer struct {
	ID, Server, MakeRank, Score, Best, Changes int64
	Name, Empire, Motto                        string
	Flag                                       int64
	Planets                                    []int64
	Claimed                                    map[int64]int64
	OnlineUntil                                int64
}
type rocketPlanet struct {
	ID, Owner, Config, Kind, Quality, Created, End, Score int64
	Settlers                                              []int64
}
type rocketUniverse struct {
	Period, Sequence int64
	Frozen           bool
	Players          map[int64]*rocketExplorer
	Planets          map[int64]*rocketPlanet
	Claims           map[int64]map[int64]int64
	Presence         map[string]int64
}

func RocketExploreWorldAccount(server int64) string {
	return fmt.Sprintf("\x00system/rocket-explore-%d", server)
}
func RocketExploreWorldInitial(account string) *storage.Role {
	return &storage.Role{ID: 9000000000841, Account: account, Attributes: map[string]any{}}
}
func (e *Engine) rocketUniverse(world *storage.Role) (rocketUniverse, error) {
	u, err := readPrivate[rocketUniverse](world, "rocket-explore:v1")
	start, _, _, _ := e.RocketWindow()
	if u.Period != start {
		u = rocketUniverse{Period: start}
	}
	if u.Players == nil {
		u.Players = map[int64]*rocketExplorer{}
	}
	if u.Planets == nil {
		u.Planets = map[int64]*rocketPlanet{}
	}
	if u.Claims == nil {
		u.Claims = map[int64]map[int64]int64{}
	}
	if u.Presence == nil {
		u.Presence = map[string]int64{}
	}
	return u, err
}
func (e *Engine) rocketFreeze(u *rocketUniverse, actor *storage.Role, roles []*storage.Role) error {
	_, makeEnd, _, _ := e.RocketWindow()
	if u.Frozen || e.Sec() < makeEnd {
		return nil
	}
	type entry struct {
		role  *storage.Role
		score int64
	}
	rows := []entry{}
	seen := map[int64]bool{}
	for _, r := range append([]*storage.Role{actor}, roles...) {
		if r.ID <= 0 || seen[r.ID] || Get(r, 1061) != Get(actor, 1061) || Get(r, Key(2004, 8034)) == 0 {
			continue
		}
		seen[r.ID] = true
		score, err := e.RocketMakeScore(r)
		if err != nil {
			return err
		}
		if score > 0 {
			rows = append(rows, entry{r, score})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		return rows[i].role.ID < rows[j].role.ID
	})
	for i, row := range rows[:min(len(rows), RocketPioneerLimit)] {
		r := row.role
		u.Players[r.ID] = &rocketExplorer{ID: r.ID, Server: Get(r, 1061), MakeRank: int64(i + 1), Name: fmt.Sprint(r.Attributes["7001"]), Planets: []int64{}, Claimed: map[int64]int64{}}
	}
	u.Frozen = true
	return nil
}
func rocketSettled(p *rocketPlanet, id int64) bool {
	for _, n := range p.Settlers {
		if n == id {
			return true
		}
	}
	return false
}
func rocketPlanetName(p *rocketPlanet) string { return fmt.Sprintf("星球·%d", p.ID) }
func rocketPlanetView(u rocketUniverse, p *rocketPlanet) map[string]any {
	owner := u.Players[p.Owner]
	return map[string]any{"planetId": p.ID, "planetConfigId": p.Config, "name": rocketPlanetName(p), "planetNo": fmt.Sprintf("KX-%06d", p.ID), "quality": p.Quality, "spec": p.Config, "kind": p.Kind, "discovererId": p.Owner, "discovererServerId": owner.Server, "discovererMakeRank": owner.MakeRank, "exploreSeq": rocketPlanetSeq(owner, p.ID), "createMs": p.Created, "settleEndMs": p.End, "settleCount": len(p.Settlers), "superEarth": false, "prosperity": p.Score, "traits": []any{}}
}
func rocketPlanetSeq(p *rocketExplorer, id int64) int64 {
	for i, n := range p.Planets {
		if n == id {
			return int64(i + 1)
		}
	}
	return 0
}
func rocketPlayerView(u rocketUniverse, p *rocketExplorer, viewer int64) map[string]any {
	list := []any{}
	for _, id := range p.Planets {
		x := u.Planets[id]
		list = append(list, map[string]any{"planetId": id, "name": rocketPlanetName(x), "quality": x.Quality, "spec": x.Config, "kind": x.Kind, "settleCount": len(x.Settlers), "settleEndMs": x.End, "viewerSettled": rocketSettled(x, viewer)})
	}
	claimed := int64(0)
	if v := u.Claims[viewer]; v != nil {
		claimed = v[p.ID]
	}
	return map[string]any{"activityId": RocketActivityID, "targetPlayerId": p.ID, "makeRank": p.MakeRank, "exploreCount": len(p.Planets), "prosperity": p.Score, "empireName": p.Empire, "empireFlagId": p.Flag, "empireMotto": p.Motto, "empireChangeCount": p.Changes, "claimedPioneerCount": claimed, "planetList": list}
}

// RocketExplore owns the server universe. The adapter locks it together with
// the real actor; a successful claim can never escape its inventory transaction.
func (e *Engine) RocketExplore(world, actor *storage.Role, roles []*storage.Role, op string, args gameconfig.Row) (any, error) {
	if err := e.RocketProject(actor); err != nil {
		return nil, err
	}
	if args.N("activityId") != RocketActivityID || Get(actor, Key(2004, 8034)) == 0 {
		return nil, Deny("rocket activity locked")
	}
	u, err := e.rocketUniverse(world)
	if err != nil {
		return nil, err
	}
	if err = e.rocketFreeze(&u, actor, roles); err != nil {
		return nil, err
	}
	p := u.Players[actor.ID]
	mutating := op == "launchShip" || op == "settlePlanet" || op == "claimPioneerAward" || op == "setEmpire"
	if mutating && !e.RocketExploring() {
		return nil, Deny("rocket exploration period unavailable")
	}
	if (op == "launchShip" || op == "setEmpire") && p == nil {
		return nil, Deny("rocket pioneer qualification unavailable")
	}
	var out any
	switch op {
	case "enter":
		u.Presence[actor.Account] = e.Sec() + 90
		if err = writePrivate(actor, "rocket-explore-view:v1", rocketQualification{u.Period, func() int64 {
			if !u.Frozen {
				return 0
			}
			if p != nil {
				return 1
			}
			return 2
		}()}); err != nil {
			return nil, err
		}
		if err = writePrivate(actor, "rocket-presence-until", e.Sec()+90); err != nil {
			return nil, err
		}
		list := []any{}
		for _, x := range u.Players {
			list = append(list, map[string]any{"playerId": x.ID, "serverId": x.Server, "makeRank": x.MakeRank, "name": x.Name})
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].(map[string]any)["makeRank"].(int64) < list[j].(map[string]any)["makeRank"].(int64)
		})
		out = map[string]any{"activityId": RocketActivityID, "makeStage": e.RocketStage(1), "exploreStage": e.RocketStage(2), "makeRankGroup": Get(actor, 1061), "pioneerList": list}
		if p != nil {
			p.OnlineUntil = e.Sec() + 90
		}
	case "heartBeat", "leave":
		if op == "leave" {
			delete(u.Presence, actor.Account)
		} else {
			u.Presence[actor.Account] = e.Sec() + 90
		}
		if p != nil {
			p.OnlineUntil = e.Sec() + 90
			if op == "leave" {
				p.OnlineUntil = 0
			}
		}
		until := e.Sec() + 90
		if op == "leave" {
			until = 0
		}
		if err = writePrivate(actor, "rocket-presence-until", until); err != nil {
			return nil, err
		}
		out = map[string]any{}
	case "playerInfo":
		list := []any{}
		for _, id := range args.A("targetPlayerIdList") {
			x := u.Players[gameconfig.Number(id)]
			if x == nil {
				return nil, Deny("unknown rocket pioneer")
			}
			list = append(list, rocketPlayerView(u, x, actor.ID))
		}
		out = map[string]any{"list": list}
	case "planetInfo":
		x := u.Planets[args.N("planetId")]
		if x == nil {
			return nil, Deny("unknown rocket planet")
		}
		offset := args.N("settlerCount")
		if offset < 0 || offset > int64(len(x.Settlers)) {
			return nil, Deny("invalid settler cursor")
		}
		out = map[string]any{"activityId": RocketActivityID, "planet": rocketPlanetView(u, x), "viewerSettled": rocketSettled(x, actor.ID), "settlerIdList": append([]int64{}, x.Settlers[offset:]...)}
	case "launchShip":
		item := args.N("itemId")
		if item < 182001 || item > 182003 || len(p.Planets) >= 100 {
			return nil, Deny("invalid exploration ship or planet limit")
		}
		if err = Spend(actor, item, 1); err != nil {
			return nil, err
		}
		kind, er := randomBelow(5)
		if er != nil {
			return nil, er
		}
		u.Sequence++
		tier := item - 182000
		_, _, end, _ := e.RocketWindow()
		x := &rocketPlanet{ID: u.Sequence, Owner: actor.ID, Config: tier, Kind: kind + 1, Quality: tier + 3, Created: e.Sec() * 1000, End: min(e.Sec()+1800, end) * 1000, Score: tier * 100, Settlers: []int64{}}
		u.Planets[x.ID] = x
		p.Planets = append(p.Planets, x.ID)
		p.Score += x.Score
		p.Best = max(p.Best, x.Score)
		a := NewAward()
		if err = e.Grant(actor, a, 182004, tier); err != nil {
			return nil, err
		}
		actor.Set(3335, len(p.Planets))
		best := u.Planets[p.Planets[0]]
		for _, id := range p.Planets {
			if u.Planets[id].Score > best.Score {
				best = u.Planets[id]
			}
		}
		if err = writePrivate(actor, "rocket-explore-rank:v1", rocketRankScore{Period: u.Period, Score: p.Score, Best: p.Best, Planet: rocketPlanetView(u, best)}); err != nil {
			return nil, err
		}
		if err = e.RocketExploreProject(actor, int64(len(p.Planets))); err != nil {
			return nil, err
		}
		out = map[string]any{"activityId": RocketActivityID, "planet": rocketPlanetView(u, x), "prosperity": p.Score, "playerInfo": rocketPlayerView(u, p, actor.ID), "awardData": a, "shopCoin": tier, "spaceshipConfigId": tier}
	case "settlePlanet":
		id := args.N("planetId")
		all := id < 0
		if all {
			id = -id
		}
		x := u.Planets[id]
		if x == nil {
			return nil, Deny("unknown rocket planet")
		}
		ids := []int64{id}
		if all {
			ids = u.Players[x.Owner].Planets
		}
		a := NewAward()
		count := int64(0)
		for _, n := range ids {
			z := u.Planets[n]
			if rocketSettled(z, actor.ID) || e.Sec()*1000 >= z.End {
				continue
			}
			if len(z.Settlers) >= 100 {
				return nil, Deny("planet visitor limit")
			}
			if err = e.Grant(actor, a, 100000, z.Config*100); err != nil {
				return nil, err
			}
			z.Settlers = append(z.Settlers, actor.ID)
			count++
		}
		if count == 0 {
			return nil, Deny("no visit reward available")
		}
		view := rocketPlanetView(u, x)
		if all {
			view["exploreSeq"] = count
		}
		out = map[string]any{"awardData": a, "planet": view}
	case "claimPioneerAward":
		target := u.Players[args.N("targetPlayerId")]
		if target == nil {
			return nil, Deny("unknown rocket pioneer")
		}
		if u.Claims[actor.ID] == nil {
			u.Claims[actor.ID] = map[int64]int64{}
		}
		n := int64(len(target.Planets))
		old := u.Claims[actor.ID][target.ID]
		award := NewAward()
		last := old
		for _, threshold := range []int64{1, 5, 10, 20, 50, 100} {
			if threshold > old && threshold <= n {
				if err = e.Grant(actor, award, 101000, 1); err != nil {
					return nil, err
				}
				last = threshold
			}
		}
		if last == old {
			return nil, Deny("no pioneer reward available")
		}
		u.Claims[actor.ID][target.ID] = last
		out = award
	case "setEmpire":
		name, _ := args["empireName"].(string)
		motto, _ := args["empireMotto"].(string)
		flag := args.N("empireFlagId")
		if p.Score < 100 || p.Changes >= 1 || strings.TrimSpace(name) == "" || !utf8.ValidString(name) || !utf8.ValidString(motto) || utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 6 || int64(utf8.RuneCountInString(motto)) > e.Config.Constants.N("KUAFU_ROCKET_EMPIRE_MOTTO_WORD_LIMIT") || strings.IndexFunc(name+motto, unicode.IsControl) >= 0 || e.Config.Get("GalaxyEmpireFlag", flag) == nil {
			return nil, Deny("invalid empire settings")
		}
		p.Changes++
		p.Empire = name
		p.Motto = motto
		p.Flag = flag
		out = map[string]any{"empireName": name, "empireMotto": motto, "empireFlagId": flag, "empireChangeCount": p.Changes}
	case "galaxyMap":
		rows := []*rocketExplorer{}
		for _, x := range u.Players {
			if x.Empire != "" {
				rows = append(rows, x)
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Score != rows[j].Score {
				return rows[i].Score > rows[j].Score
			}
			return rows[i].ID < rows[j].ID
		})
		list := []any{}
		for i, x := range rows[:min(len(rows), 100)] {
			list = append(list, map[string]any{"playerId": x.ID, "serverId": x.Server, "playerName": x.Name, "empireName": x.Empire, "empireFlagId": x.Flag, "empireMotto": x.Motto, "prosperity": x.Score, "slot": i + 1, "rank": i + 1})
		}
		out = map[string]any{"empireList": list}
	default:
		return nil, Deny("unsupported rocket exploration operation")
	}
	return out, writePrivate(world, "rocket-explore:v1", u)
}
