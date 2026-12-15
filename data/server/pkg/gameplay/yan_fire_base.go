package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const YanFireActivityID int64 = 813
const yanFireKey = "yanFire:world:v1"

// Local simulation rules: weekly UTC+8 roster, real guilds in ascending ID
// order, pioneer grade, original 16h/24h/34h signup phase boundaries.
type YanFireUnion struct {
	ID, Rank, Camp, ChosenAt int64
	Members                  map[int64]UnionMember
}
type YanFireWorld struct {
	Period int64
	Unions map[int64]*YanFireUnion
}

func (e *Engine) yanFireWorld(shared *storage.Role) (*YanFireWorld, error) {
	w, err := readPrivate[*YanFireWorld](shared, yanFireKey)
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if w != nil && w.Period == start {
		e.yanFireSettleChoices(w)
		return w, nil
	}
	registry, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	w = &YanFireWorld{Period: start, Unions: map[int64]*YanFireUnion{}}
	ids := []int64{}
	for id, g := range registry.Guilds {
		if g != nil && len(g.Members) > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	// No dummy guilds or roles are inserted to fill an empty camp.
	for i, id := range ids {
		if i >= 100 {
			break
		}
		g := registry.Guilds[id]
		members := map[int64]UnionMember{}
		for role, m := range g.Members {
			members[role] = m
		}
		w.Unions[id] = &YanFireUnion{ID: id, Rank: int64(i + 1), Members: members}
	}
	e.yanFireSettleChoices(w)
	return w, nil
}

// At the original selection deadline, assign only actual undecided guilds to
// the least populated camp. Persisting this once prevents late-login starvation.
func (e *Engine) yanFireSettleChoices(w *YanFireWorld) {
	deadline := w.Period + 24*3600 + 5
	if e.Sec() < deadline {
		return
	}
	counts := [4]int{}
	ids := []int64{}
	for id, g := range w.Unions {
		if g.Camp > 0 && g.Camp <= 3 {
			counts[g.Camp] += len(g.Members)
		} else {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		camp := int64(1)
		for c := int64(2); c <= 3; c++ {
			if counts[c] < counts[camp] {
				camp = c
			}
		}
		g := w.Unions[id]
		g.Camp, g.ChosenAt = camp, deadline*1000
		counts[camp] += len(g.Members)
	}
}

func (w *YanFireWorld) member(actor *storage.Role) *YanFireUnion {
	for _, g := range w.Unions {
		if m, ok := g.Members[actor.ID]; ok && m.Account == actor.Account {
			return g
		}
	}
	return nil
}
func (e *Engine) yanFireProject(actor *storage.Role, g *YanFireUnion) {
	camp := int64(0)
	if g != nil {
		camp = g.Camp
		actor.Set(1195, 1)
	} else {
		actor.Set(1195, 0)
	}
	actor.Set(7195, camp)
	actor.Set(16195, camp)
}

func yanFireChooseView(w *YanFireWorld, mine *YanFireUnion) any {
	camps := []any{}
	least, count := int64(1), int(^uint(0)>>1)
	for camp := int64(1); camp <= 3; camp++ {
		guilds := []any{}
		ids := []int64{}
		players := 0
		for id, g := range w.Unions {
			if g.Camp == camp {
				ids = append(ids, id)
				players += len(g.Members)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			guilds = append(guilds, map[string]any{"unionId": id, "grade": 1})
		}
		camps = append(camps, map[string]any{"campId": camp, "playerNum": players, "unionInfoList": guilds})
		if players < count {
			least, count = camp, players
		}
	}
	guild, camp, chosen, grade := int64(0), int64(0), int64(0), int64(0)
	if mine != nil {
		guild, camp, chosen, grade = mine.ID, mine.Camp, mine.ChosenAt, 1
	}
	return map[string]any{"campInfoList": camps, "recommendCampId": least, "myUnionId": guild, "myCampId": camp, "lastChooseCampTime": chosen, "myUnionGrade": grade}
}

// Caller owns actor and shared union-world in one TransactionMany. Read methods
// also persist the roster snapshot so later guild changes cannot alter eligibility.
func (e *Engine) YanFireBase(shared, actor *storage.Role, op string, id, camp int64) (any, error) {
	if id != YanFireActivityID || Get(actor, Key(2004, 5038)) == 0 {
		return nil, Deny("yan fire activity unavailable")
	}
	w, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	mine := w.member(actor)
	var result any
	switch op {
	case "getPlayerData":
		guild, rank := int64(0), int64(0)
		if mine != nil {
			guild, rank = mine.ID, mine.Rank
		}
		out := map[string]any{"unionId": guild, "selfRank": rank}
		if err = e.YanFireSettlementPlayerData(shared, actor, out); err != nil {
			return nil, err
		}
		result = out
	case "enterChoose":
		if mine == nil {
			return nil, Deny("not in weekly guild roster")
		}
		result = yanFireChooseView(w, mine)
	case "selectChoose":
		if mine == nil || camp < 1 || camp > 3 {
			return nil, Deny("invalid camp or unqualified guild")
		}
		// Both original UI and current authoritative guild authority must permit it.
		registry, err := ReadUnions(shared)
		if err != nil {
			return nil, err
		}
		g := registry.Guilds[mine.ID]
		if g == nil {
			return nil, Deny("guild no longer exists")
		}
		member, ok := g.Members[actor.ID]
		if !ok || member.Account != actor.Account || (member.Job != 1 && member.Job != 6) {
			return nil, Deny("guild leader or adviser required")
		}
		elapsed := e.Sec() - w.Period
		if elapsed < 16*3600 || elapsed >= 24*3600+5 {
			return nil, Deny("camp selection closed")
		}
		if mine.Camp == camp {
			return nil, Deny("camp already selected")
		}
		if mine.ChosenAt > 0 && e.Sec()*1000 < mine.ChosenAt+60000 {
			return nil, Deny("camp selection cooldown")
		}
		mine.Camp, mine.ChosenAt = camp, e.Sec()*1000
		result = yanFireChooseView(w, mine)
	case "syncPlayerDt":
		if mine == nil {
			return nil, Deny("not in weekly guild roster")
		}
		result = map[string]any{"unionId": mine.ID, "campId": mine.Camp}
	default:
		return nil, Deny("unknown yan fire foundation operation")
	}
	e.yanFireProject(actor, mine)
	if err = writePrivate(shared, yanFireKey, w); err != nil {
		return nil, err
	}
	return result, nil
}
