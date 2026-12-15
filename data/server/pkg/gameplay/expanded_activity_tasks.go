package gameplay

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

// Local task policy, separated from client tables. Values come from committed
// gameplay state; identical native type keys always receive identical values.
//
//go:embed catalogs/expanded_activity_tasks.json
var expandedTaskJSON []byte

type expandedTaskGroup struct {
	Day                          int64
	Activity, ID, Type, Category int64
	Source, Title, Description   string
	Targets, Rewards             []int64
	Daily                        bool
}

var expandedTasks = func() []expandedTaskGroup {
	var c struct {
		Version int
		Groups  []expandedTaskGroup
	}
	if err := json.Unmarshal(expandedTaskJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 {
		panic("invalid expanded task version")
	}
	seen := map[string]bool{}
	for _, g := range c.Groups {
		if len(g.Targets) == 0 || len(g.Targets) != len(g.Rewards) {
			panic("invalid expanded task tiers")
		}
		for i, n := range g.Targets {
			k := fmt.Sprintf("%d:%d", g.Activity, g.ID+int64(i))
			if n <= 0 || g.Rewards[i] <= 0 || seen[k] || i > 0 && n <= g.Targets[i-1] {
				panic("invalid expanded task rule")
			}
			seen[k] = true
		}
	}
	return c.Groups
}()

func ExpandedActivityTaskVersion() string {
	return fmt.Sprintf("tasks-%x", sha256.Sum256(expandedTaskJSON))
}
func ExpandedActivityTaskKnown(id int64) bool {
	for _, g := range expandedTasks {
		if g.Activity == id {
			return true
		}
	}
	return false
}
func ExpandedActivityTaskID(activity, id int64) bool {
	for _, g := range expandedTasks {
		if g.Activity == activity && id >= g.ID && id < g.ID+int64(len(g.Targets)) {
			return true
		}
	}
	return false
}

type expandedTaskLedger struct {
	Period, Day int64
	Claimed     map[int64]bool
}

func (e *Engine) expandedTaskLedger(r *storage.Role, id int64) (*expandedTaskLedger, error) {
	st, err := readPrivate[*expandedTaskLedger](r, fmt.Sprintf("expanded-tasks:%d:v1", id))
	if err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	day := (e.Sec() + 28800) / 86400
	if st == nil || st.Period != p {
		st = &expandedTaskLedger{Period: p, Day: day}
	}
	if st.Claimed == nil {
		st.Claimed = map[int64]bool{}
	}
	if st.Day != day {
		for _, g := range expandedTasks {
			if g.Activity == id && g.Daily {
				for i := range g.Targets {
					delete(st.Claimed, g.ID+int64(i))
				}
			}
		}
		st.Day = day
	}
	return st, nil
}
func (e *Engine) expandedTaskUnlocked(r *storage.Role, id int64) bool {
	switch id {
	case 814, 816, 817:
		return e.JoyLifePublished(r)
	case 809:
		return Get(r, Key(2004, 975)) > 0
	case 818:
		return Get(r, Key(2004, 8022)) > 0
	case 847:
		return Get(r, Key(2004, 8012)) > 0
	case 868:
		return Get(r, Key(2004, 6151)) > 0
	case 864:
		return Get(r, Key(2004, 5070)) > 0
	}
	return false
}
func (e *Engine) expandedTaskValue(world, r *storage.Role, g expandedTaskGroup, st *expandedTaskLedger) (int64, error) {
	period, _, _ := e.activityPeriod()
	switch g.Source {
	case "budo_daily", "budo_score":
		return e.budoTaskValue(r, g.Source, period)
	case "laurel_daily":
		day := (e.Sec()-period)/86400 + 1
		if day != g.Day {
			return 0, nil
		}
		s, err := e.laurelState(r)
		if err != nil {
			return 0, err
		}
		return s.Daily, nil
	case "realm", "power", "grids":
		if g.Activity == 814 {
			return e.expandedPracticeTaskValue(r, g.Source, period)
		}
		p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(g.Activity))
		if err != nil {
			return 0, err
		}
		if p == nil || p.Period != period {
			return 0, nil
		}
		if p.ActivityID != g.Activity || p.Kind != JoyLifeCivilizationKind(g.Activity) || e.joyCivilRow("JoylifeState", p.Kind, p.StateID) == nil {
			return 0, Deny("invalid task civilization state")
		}
		if g.Source == "realm" {
			return p.StateID, nil
		}
		if g.Source == "power" {
			_, v := e.joyCivilProperty(p)
			if p.Forge != nil {
				v = max(v, p.Forge.MaxPower)
			}
			return v, nil
		}
		count := int64(0)
		for _, m := range p.Missions {
			if m == nil {
				continue
			}
			seen := map[string]bool{}
			for _, grid := range m.Grids {
				if grid != nil && grid.FinishStatus == 2 {
					key := fmt.Sprintf("%d:%d", grid.X, grid.Y)
					if !seen[key] {
						seen[key] = true
						count++
					}
				}
			}
		}
		return count, nil
	case "task_points":
		count := int64(0)
		for _, v := range expandedTasks {
			if v.Activity == g.Activity && v.Type == 304 {
				for i := range v.Targets {
					if st.Claimed[v.ID+int64(i)] {
						count += 10
					}
				}
			}
		}
		return count, nil
	case "explore":
		p, err := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
		if err != nil {
			return 0, err
		}
		if p != nil && p.Period == period {
			return max(int64(0), p.Score), nil
		}
		return 0, nil
	case "union_kills":
		if world == nil {
			return 0, nil
		}
		unions, err := ReadUnions(world)
		if err != nil {
			return 0, err
		}
		guild := unions.ForRole(r.ID)
		if guild == nil || guild.Members[r.ID].Account != r.Account {
			return 0, nil
		}
		roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
		if err != nil {
			return 0, err
		}
		if roster == nil || roster.Period != period || roster.Guilds[guild.ID] == nil || roster.Guilds[guild.ID].Members[r.ID] != r.Account {
			return 0, nil
		}
		b, err := readPrivate[*ChaosCityBattleBook](world, chaosCityBattleKey)
		if err != nil {
			return 0, err
		}
		if b == nil || b.Period != period {
			return 0, nil
		}
		count := int64(0)
		for _, n := range b.Contributions[guild.ID] {
			if n < 0 || n > 9007199254740991-count {
				return 0, Deny("invalid union task contribution")
			}
			count += n
		}
		return count / 1000, nil
	case "pet_score":
		if r.State["petFight:period"] == period {
			return max(int64(0), Get(r, 3115)), nil
		}
		return 0, nil
	case "pet_daily":
		if r.State["petFight:day"] != (e.Sec()+28800)/86400 {
			return 0, nil
		}
		n := int64(0)
		for _, pet := range e.Config.Tables["Pet"] {
			n += max(int64(0), Get(r, Key(2115, pet.N("tid"))))
		}
		return n, nil
	case "transport_draw", "transport_give":
		s, err := e.transportState(r)
		if err != nil {
			return 0, err
		}
		if g.Source == "transport_draw" {
			return s.TaskDailyDraws, nil
		}
		return s.TaskDailyGiven, nil
	}
	return 0, Deny("unknown expanded task source")
}
func (e *Engine) ExpandedActivityTaskConditions(world, r *storage.Role, id int64) ([]any, []any, error) {
	if !ExpandedActivityTaskKnown(id) || !e.expandedTaskUnlocked(r, id) {
		return nil, nil, Deny("expanded task activity unavailable")
	}
	st, err := e.expandedTaskLedger(r, id)
	if err != nil {
		return nil, nil, err
	}
	configs, data := []any{}, []any{}
	for _, g := range expandedTasks {
		if g.Activity != id {
			continue
		}
		value, er := e.expandedTaskValue(world, r, g, st)
		if er != nil {
			return nil, nil, er
		}
		refresh := int64(0)
		if g.Daily {
			refresh = 1
		}
		for i, target := range g.Targets {
			cid := g.ID + int64(i)
			param := []string{fmt.Sprint(target)}
			if g.Type == 303 {
				param = append(param, fmt.Sprint(i+1))
			}
			desc := g.Description
			if id == BudoActivityID {
				desc = strings.ReplaceAll(desc, "{0}", fmt.Sprint(target))
			}
			ext := fmt.Sprint(g.Category)
			if g.Day > 0 {
				ext = fmt.Sprintf("%d|%d", g.Category, g.Day)
			}
			if g.Source == "realm" {
				kind := JoyLifeCivilizationKind(id)
				if id == 814 {
					kind = 220
				}
				desc = "达到" + fmt.Sprint(e.joyCivilRow("JoylifeState", kind, target)["name"])
			}
			reward := fmt.Sprintf("101000=%d", g.Rewards[i])
			themeParts := []string{}
			for _, p := range activityTaskThemePrizes(id, cid, 0) {
				themeParts = append(themeParts, fmt.Sprintf("%d=%d", p.Item, p.Count))
			}
			if len(themeParts) > 0 {
				if id == BudoActivityID {
					reward = strings.Join(themeParts, "|") + "|" + reward
				} else {
					reward += "|" + strings.Join(themeParts, "|")
				}
			}
			configs = append(configs, map[string]any{"activityId": id, "conditionId": cid, "type": g.Type, "title": g.Title, "desc": desc, "param": param, "rewards": reward, "masterRewards": "", "extendParam": ext, "extendParam2": "", "jumpId": 0, "group": 1, "refresh": refresh, "limitOptionalGroup": 0, "serverRound": 1})
			data = append(data, map[string]any{"conditionId": cid, "value": fmt.Sprint(value), "getReward": st.Claimed[cid], "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
		}
	}
	return configs, data, nil
}
func (e *Engine) DecorateExpandedActivityTasks(world, r *storage.Role, id int64, detail any) (any, error) {
	configs, data, err := e.ExpandedActivityTaskConditions(world, r, id)
	if err != nil {
		return nil, err
	}
	result := detail.(map[string]any)
	cfg := result["detailConfig"].(map[string]any)
	common := cfg["commonConfig"].(map[string]any)
	keep := func(rows []any) []any {
		out := []any{}
		for _, raw := range rows {
			row := raw.(map[string]any)
			cid := int64(0)
			switch v := row["conditionId"].(type) {
			case int64:
				cid = v
			case int:
				cid = int64(v)
			}
			if !ExpandedActivityTaskID(id, cid) {
				out = append(out, raw)
			}
		}
		return out
	}
	common["conditionConfig"] = append(keep(common["conditionConfig"].([]any)), configs...)
	result["conditionDataList"] = append(keep(result["conditionDataList"].([]any)), data...)
	if !strings.HasSuffix(fmt.Sprint(cfg["md5"]), ExpandedActivityTaskVersion()) {
		cfg["md5"] = fmt.Sprint(cfg["md5"]) + ExpandedActivityTaskVersion()
	}
	return result, nil
}

// Caller must hold world and actor in one storage transaction for alliance tasks.
// Validate the complete requested batch before any asset or claim mutation.
func (e *Engine) ExpandedActivityTaskClaim(world, r *storage.Role, id int64, ids []int64) (*Award, error) {
	start, _, _ := e.activityPeriod()
	if id == 818 && e.Sec() < start+86400 {
		return nil, Deny("chaos task activity has not begun")
	}
	if !e.expandedTaskUnlocked(r, id) || !e.activityOpen() || len(ids) == 0 || len(ids) > 100 {
		return nil, Deny("expanded task claim unavailable")
	}
	st, err := e.expandedTaskLedger(r, id)
	if err != nil {
		return nil, err
	}
	rewards := map[int64]int64{}
	for _, cid := range ids {
		if rewards[cid] != 0 || st.Claimed[cid] {
			return nil, Deny("expanded task already claimed")
		}
		found := false
		for _, g := range expandedTasks {
			i := cid - g.ID
			if g.Activity != id || i < 0 || i >= int64(len(g.Targets)) {
				continue
			}
			if g.Source == "union_kills" && world == nil {
				return nil, Deny("alliance task requires world transaction")
			}
			v, er := e.expandedTaskValue(world, r, g, st)
			if er != nil {
				return nil, er
			}
			if v < g.Targets[i] {
				return nil, Deny("expanded task incomplete")
			}
			rewards[cid] = g.Rewards[i]
			found = true
			break
		}
		if !found {
			return nil, Deny("unknown expanded task")
		}
	}
	award := NewAward()
	for _, cid := range ids {
		if err = e.Grant(r, award, 101000, rewards[cid]); err != nil {
			return nil, err
		}
		for _, p := range activityTaskThemePrizes(id, cid, 0) {
			if err = e.Grant(r, award, p.Item, p.Count); err != nil {
				return nil, err
			}
		}
		st.Claimed[cid] = true
	}
	if err = writePrivate(r, fmt.Sprintf("expanded-tasks:%d:v1", id), st); err != nil {
		return nil, err
	}
	return award, nil
}
