package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

type GradeQuota struct {
	Grade int64
	Count int64
}

func (e *Engine) gradeBase(level int64) map[int64]int64 {
	capacity := e.Config.Get("Union", level).N("people_limit")
	return map[int64]int64{1: max(int64(0), capacity-7), 2: 4, 3: 2, 4: 1}
}
func (e *Engine) GradeBackendConfigs() []any {
	levels := []int64{}
	for _, row := range e.Config.Tables["Union"] {
		levels = append(levels, row.N("tid"))
	}
	sort.Slice(levels, func(i, j int) bool { return levels[i] < levels[j] })
	parts := []string{}
	for _, lv := range levels {
		base := e.gradeBase(lv)
		parts = append(parts, fmt.Sprintf("%d:%d:%d:%d:%d", lv, base[4], base[3], base[2], base[1]))
	}
	return []any{map[string]any{"key": "CL_CHANNEL_CROSS_UNION_GRADE_COUNT_LIMIT", "value": strings.Join(parts, "|")}, map[string]any{"key": "CL_CHANEL_PLAYER_MONTHLY_GRADE_DAY", "value": "0"}}
}

// This endpoint displays existing, persisted civilization grades. It does not
// invent a monthly evaluation or promote an ungraded role just to fill a list.
func (e *Engine) GradeRank(actor *storage.Role, roles []*storage.Role) (any, error) {
	if e.Config.Get("UnionEvaluate", Get(actor, 49001)) == nil {
		return nil, Deny("invalid civilization grade")
	}
	selected := []*storage.Role{}
	for _, r := range roles {
		if Get(r, 1061) == Get(actor, 1061) && Get(r, 49001) > 0 && e.Config.Get("UnionEvaluate", Get(r, 49001)) != nil {
			selected = append(selected, r)
		}
	}
	sort.Slice(selected, func(i, j int) bool {
		a, b := Get(selected[i], 49001), Get(selected[j], 49001)
		if a != b {
			return a > b
		}
		a, b = Get(selected[i], 62099), Get(selected[j], 62099)
		if a != b {
			return a > b
		}
		return selected[i].ID < selected[j].ID
	})
	list := []any{}
	mine := int64(0)
	for i, r := range selected {
		if r.ID == actor.ID {
			mine = int64(i) + 1
		}
		if len(list) < 100 {
			list = append(list, map[string]any{"playerId": r.ID, "grade": Get(r, 49001)})
		}
	}
	return map[string]any{"rankList": list, "myRank": mine, "myGrade": Get(actor, 49001)}, nil
}

func (e *Engine) ProjectUnionGrade(shared *storage.Role, g *UnionData, roles map[string]*storage.Role) error {
	if g == nil {
		return nil
	}
	delta, err := readPrivate[map[int64]int64](shared, fmt.Sprintf("grade:quota:%d", g.ID))
	if err != nil {
		return err
	}
	base := e.gradeBase(g.Level)
	counts := map[int64]int64{}
	for _, member := range g.Members {
		r := roles[member.Account]
		if r == nil {
			return ErrUnionParticipants
		}
		grade := Get(r, 49001)
		if e.Config.Get("UnionEvaluate", grade) == nil {
			return Deny("invalid member civilization grade")
		}
		counts[grade]++
	}
	for _, member := range g.Members {
		r := roles[member.Account]
		for _, grade := range e.Config.Tables["UnionEvaluate"] {
			id := grade.N("tid")
			r.Set(Key(37052, id), counts[id])
			limit := int64(0)
			if id != 0 {
				limit = base[id] + delta[id]
			}
			r.Set(Key(38052, id), limit)
		}
	}
	return nil
}

func (e *Engine) GradeSetting(shared, actor *storage.Role, roles map[string]*storage.Role, settings []GradeQuota) error {
	registry, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	g := registry.ForRole(actor.ID)
	// Recruitment settings follow the existing local union recruit permission:
	// leader (1) and recruiter (7). This is not inferred from a localized label.
	if g == nil || g.Members[actor.ID].Job != 1 && g.Members[actor.ID].Job != 7 {
		return Deny("union recruitment permission required")
	}
	if len(settings) != 4 {
		return Deny("all civilization quota grades required")
	}
	base := e.gradeBase(g.Level)
	delta := map[int64]int64{}
	sum := int64(0)
	counts := map[int64]int64{}
	for _, member := range g.Members {
		r := roles[member.Account]
		if r == nil {
			return ErrUnionParticipants
		}
		counts[Get(r, 49001)]++
	}
	for _, v := range settings {
		if v.Grade < 1 || v.Grade > 4 || e.Config.Get("UnionEvaluate", v.Grade) == nil {
			return Deny("invalid civilization quota grade")
		}
		if _, ok := delta[v.Grade]; ok {
			return Deny("duplicate civilization quota grade")
		}
		limit := base[v.Grade] + v.Count
		capacity := e.Config.Get("Union", g.Level).N("people_limit")
		if v.Count < -1000 || v.Count > 1000 || limit < counts[v.Grade] || limit < 0 || limit > capacity {
			return Deny("civilization quota below members or above capacity")
		}
		delta[v.Grade] = v.Count
		sum += v.Count
	}
	if sum != 0 {
		return Deny("civilization quota capacity must be conserved")
	}
	if err = writePrivate(shared, fmt.Sprintf("grade:quota:%d", g.ID), delta); err != nil {
		return err
	}
	return e.ProjectUnionGrade(shared, g, roles)
}
