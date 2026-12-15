package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

const yanFireSettlementKey = "yanFire:settlement:v1"

type YanFireSettlementUnion struct {
	ID, Leader, Camp, Score, Flag int64
	Name                          string
}
type YanFireSettlement struct {
	Period, Champion, Camp, Tribute, LastCollect int64
	Unions                                       []YanFireSettlementUnion
	Scores                                       map[int64]int64
	Jobs                                         map[int64]int64
	ClaimedJobs                                  map[int64]bool
	ClaimedRoles                                 map[int64]bool
	WorshipDay, NormalWorship                    map[int64]int64
}

func (e *Engine) yanFireSettlement(shared *storage.Role, roster *YanFireWorld) (*YanFireSettlement, error) {
	w, err := readPrivate[*YanFireSettlement](shared, yanFireSettlementKey)
	if err != nil {
		return nil, err
	}
	if w != nil && w.Period == roster.Period {
		return w, nil
	}
	w = &YanFireSettlement{Period: roster.Period, Unions: []YanFireSettlementUnion{}, Scores: map[int64]int64{}, Jobs: map[int64]int64{}, ClaimedJobs: map[int64]bool{}, ClaimedRoles: map[int64]bool{}, WorshipDay: map[int64]int64{}, NormalWorship: map[int64]int64{}}
	if e.Sec() < roster.Period+106*3600 {
		return w, nil
	}
	battle, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil {
		return nil, err
	}
	if battle == nil || battle.Period != roster.Period {
		return w, writePrivate(shared, yanFireSettlementKey, w)
	}
	e.yanFireSettle(battle)
	e.yanFireCombatTick(battle)
	if err = writePrivate(shared, yanFireBattleKey, battle); err != nil {
		return nil, err
	}
	live, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	for id, g := range roster.Unions {
		score, leader := int64(0), int64(0)
		for pid, m := range g.Members {
			n := yanFireCombat(battle).Scores[pid]
			w.Scores[pid] = n
			if n < 0 || score > 9007199254740991-n {
				return nil, Deny("settlement score overflow")
			}
			score += n
			if m.Job == 1 && (leader == 0 || pid < leader) {
				leader = pid
			}
		}
		// A login-only guild earns no settlement office or ranking entitlement.
		if score <= 0 || leader == 0 {
			continue
		}
		row := YanFireSettlementUnion{ID: id, Leader: leader, Camp: g.Camp, Score: score}
		if current := live.Guilds[id]; current != nil {
			row.Name = current.Name
			row.Flag = current.Flag
		}
		w.Unions = append(w.Unions, row)
	}
	sort.Slice(w.Unions, func(i, j int) bool {
		if w.Unions[i].Score != w.Unions[j].Score {
			return w.Unions[i].Score > w.Unions[j].Score
		}
		return w.Unions[i].ID < w.Unions[j].ID
	})
	if len(w.Unions) > 0 {
		w.Champion = w.Unions[0].Leader
		w.Camp = w.Unions[0].Camp
		w.Jobs[1] = w.Champion
	}
	return w, writePrivate(shared, yanFireSettlementKey, w)
}
func yanFireSettlementJob(w *YanFireSettlement, actor int64) int64 {
	for job, id := range w.Jobs {
		if id == actor {
			return job
		}
	}
	return 0
}
func yanFireSettlementProject(actor *storage.Role, w *YanFireSettlement) {
	actor.Set(Key(37195, YanFireActivityID), yanFireSettlementJob(w, actor.ID))
	actor.Set(40195, w.ClaimedRoles[actor.ID])
	actor.Set(54195, w.WorshipDay[actor.ID])
	actor.Set(56195, w.LastCollect)
	actor.Set(57195, w.NormalWorship[actor.ID])
}
func (e *Engine) YanFireSettlementPlayerData(shared, actor *storage.Role, out map[string]any) error {
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return err
	}
	w, err := e.yanFireSettlement(shared, roster)
	if err != nil {
		return err
	}
	top := []any{}
	for _, u := range w.Unions[:min(3, len(w.Unions))] {
		top = append(top, map[string]any{"id": u.ID, "name": u.Name, "flag": u.Flag})
	}
	out["firstUnionMasterId"] = w.Champion
	out["top3Union"] = top
	out["canWorship"] = roster.member(actor) != nil && w.Champion > 0 && w.Champion != actor.ID && w.NormalWorship[actor.ID] != YanFireActivityID && e.Sec() >= roster.Period+107*3600
	yanFireSettlementProject(actor, w)
	return nil
}

type YanFireSettlementArgs struct {
	ActivityID, Job, RoleID, UnionID int64
	All, SameCamp                    bool
	Find                             string
	Names                            map[int64]string
}

func (e *Engine) YanFireSettlementCommand(shared, actor *storage.Role, op string, args YanFireSettlementArgs) (any, error) {
	if args.ActivityID != YanFireActivityID || Get(actor, Key(2004, 5038)) == 0 {
		return nil, Deny("yan fire settlement unavailable")
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	guild := roster.member(actor)
	if guild == nil {
		return nil, Deny("not in the actual weekly roster")
	}
	w, err := e.yanFireSettlement(shared, roster)
	if err != nil {
		return nil, err
	}
	if e.Sec() < roster.Period+107*3600 || e.Sec() >= roster.Period+7*86400 {
		return nil, Deny("not in the settlement window")
	}
	view := func() any {
		jobs := []any{}
		for job := int64(1); job <= 9; job++ {
			if id := w.Jobs[job]; id > 0 {
				jobs = append(jobs, map[string]any{"job": job, "roleId": id})
			}
		}
		return map[string]any{"jobList": jobs}
	}
	var out any
	switch op {
	case "getJobList":
		out = view()
	case "getJobAppointList":
		rows := []any{}
		ids := []int64{}
		for id := range roster.Unions {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			g := roster.Unions[id]
			if args.UnionID > 0 && id != args.UnionID || (g.Camp == w.Camp) != args.SameCamp {
				continue
			}
			people := []int64{}
			for id := range g.Members {
				people = append(people, id)
			}
			sort.Slice(people, func(i, j int) bool { return people[i] < people[j] })
			for _, id := range people {
				m := g.Members[id]
				if !args.All && id != actor.ID {
					continue
				}
				if !args.SameCamp && m.Job != 1 {
					continue
				}
				if args.Find != "" && !strings.Contains(strconv.FormatInt(id, 10), args.Find) && !strings.Contains(args.Names[id], args.Find) {
					continue
				}
				rows = append(rows, map[string]any{"roleId": id, "unionId": g.ID, "score": w.Scores[id]})
			}
		}
		out = map[string]any{"roleList": rows}
	case "appointJob":
		if w.Champion == 0 || actor.ID != w.Champion || args.Job < 2 || args.Job > 9 {
			return nil, Deny("only the settled champion may appoint offices")
		}
		if w.Jobs[args.Job] != 0 {
			return nil, Deny("office already appointed this period")
		}
		if yanFireSettlementJob(w, args.RoleID) != 0 {
			return nil, Deny("role already has an office")
		}
		var target *YanFireUnion
		var member UnionMember
		for _, g := range roster.Unions {
			if m, ok := g.Members[args.RoleID]; ok {
				target = g
				member = m
				break
			}
		}
		if target == nil || args.Job <= 5 && target.Camp != w.Camp || args.Job >= 6 && (target.Camp == w.Camp || member.Job != 1) {
			return nil, Deny("office target has no camp qualification")
		}
		w.Jobs[args.Job] = args.RoleID
		out = view()
	case "worship", "normalWorship":
		if w.Champion == 0 || actor.ID == w.Champion {
			return nil, Deny("no other actual champion to worship")
		}
		if op == "normalWorship" {
			if w.NormalWorship[actor.ID] == YanFireActivityID {
				return nil, Deny("activity worship already claimed")
			}
		} else {
			last := w.WorshipDay[actor.ID]
			if last > 0 && (last+28800)/86400 == (e.Sec()+28800)/86400 {
				return nil, Deny("daily worship already claimed")
			}
		}
		if op == "worship" && w.Tribute > 9007199254740991-specialFixedReward("YanJobWorship") {
			return nil, Deny("tribute overflow")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, specialFixedReward("YanJobWorship")); err != nil {
			return nil, err
		}
		if op == "normalWorship" {
			w.NormalWorship[actor.ID] = YanFireActivityID
		} else {
			w.WorshipDay[actor.ID] = e.Sec()
			w.Tribute += specialFixedReward("YanJobWorship")
		}
		out = award
	case "getLittleReward":
		job := yanFireSettlementJob(w, actor.ID)
		if job == 0 || job >= 6 || w.ClaimedJobs[job] || w.ClaimedRoles[actor.ID] {
			return nil, Deny("office reward not claimable")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, specialFixedReward("YanJob")); err != nil {
			return nil, err
		}
		w.ClaimedJobs[job] = true
		w.ClaimedRoles[actor.ID] = true
		out = award
	case "collectReward":
		enemy := false
		for job, id := range w.Jobs {
			if job >= 6 && id > 0 {
				enemy = true
			}
		}
		if actor.ID != w.Champion || !enemy || w.Tribute <= 0 || w.LastCollect > 0 && e.Sec()-w.LastCollect < 3600 {
			return nil, Deny("no collectible earned tribute")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, w.Tribute); err != nil {
			return nil, err
		}
		w.Tribute = 0
		w.LastCollect = e.Sec()
		out = award
	default:
		return nil, Deny("unknown settlement operation")
	}
	yanFireSettlementProject(actor, w)
	if err = writePrivate(shared, yanFireSettlementKey, w); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, yanFireKey, roster); err != nil {
		return nil, err
	}
	return out, nil
}

// Snapshot projection does not create or settle a new period.
func (e *Engine) YanFireSettlementProject(shared, actor *storage.Role) error {
	w, err := readPrivate[*YanFireSettlement](shared, yanFireSettlementKey)
	if err != nil {
		return err
	}
	period, _, _ := e.activityPeriod()
	if w != nil && w.Period == period {
		yanFireSettlementProject(actor, w)
	}
	return nil
}

// Only frozen, actual roster accounts are eligible; no synthetic recipients.
func YanFireSettlementAccounts(shared *storage.Role) (map[int64]string, error) {
	w, err := readPrivate[*YanFireWorld](shared, yanFireKey)
	if err != nil || w == nil {
		return nil, err
	}
	out := map[int64]string{}
	for _, g := range w.Unions {
		for id, m := range g.Members {
			out[id] = m.Account
		}
	}
	return out, nil
}
