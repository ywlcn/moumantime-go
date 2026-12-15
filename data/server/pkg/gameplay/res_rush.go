package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const ResRushWorldKey = "res-rush:world:v1"
const resRushPlayerKey = "res-rush:player:v1"

type RushScore struct {
	RoleID  int64  `json:"roleId"`
	Speed   int64  `json:"speed"`
	Account string `json:"account"`
	Max     int64  `json:"max"`
}
type RushStage struct {
	Tid, Opened, Closed, ShowEnd int64
	Scores                       []RushScore
}
type RushWorld struct {
	Version               int
	Server, Born, Sampled int64
	Current               int
	Stages                map[int64]*RushStage
	Identities            map[int64]string
}
type rushPlayer struct {
	Version                                       int
	ID, Server                                    int64
	Account                                       string
	Task, Achieve, ServerGot, Thumbs, Compensated map[int64]bool
}

func ReadResRush(world *storage.Role) (*RushWorld, error) {
	w, err := readPrivate[*RushWorld](world, ResRushWorldKey)
	if err != nil {
		return nil, err
	}
	if w != nil && w.Version != 1 {
		return nil, Deny("unsupported res rush world")
	}
	return w, nil
}

func (e *Engine) ResRushCheckpoint(world *storage.Role) error {
	w, err := ReadResRush(world)
	if err != nil {
		return err
	}
	if w == nil || w.Sampled > e.Sec() {
		return Deny("invalid res rush checkpoint")
	}
	w.Sampled = e.Sec()
	return writePrivate(world, ResRushWorldKey, w)
}
func (e *Engine) rushPlayer(r *storage.Role) (*rushPlayer, error) {
	p, err := readPrivate[*rushPlayer](r, resRushPlayerKey)
	if err != nil {
		return nil, err
	}
	if p == nil {
		p = &rushPlayer{Version: 1, ID: r.ID, Server: Get(r, 1061), Account: r.Account, Task: map[int64]bool{}, Achieve: map[int64]bool{}, ServerGot: map[int64]bool{}, Thumbs: map[int64]bool{}, Compensated: map[int64]bool{}}
		// Preserve old positive receipts conservatively: migration never repays them.
		for _, x := range e.Config.Tables["ResRushTask"] {
			p.Task[x.N("tid")] = Get(r, Key(1129, x.N("tid"))) != 0
		}
		for _, x := range e.Config.Tables["ResRushAchieve"] {
			p.Achieve[x.N("tid")] = Get(r, Key(2129, x.N("tid"))) != 0
		}
		for _, x := range e.Config.Tables["ResRushType"] {
			id := x.N("tid")
			p.ServerGot[id] = Get(r, Key(3129, id)) != 0
			p.Thumbs[id] = Get(r, Key(4129, id)) != 0
		}
	}
	if p.Version != 1 || p.ID != r.ID || p.Server != Get(r, 1061) || p.Account != r.Account || p.Task == nil || p.Achieve == nil || p.ServerGot == nil || p.Thumbs == nil || p.Compensated == nil {
		return nil, Deny("res rush player identity changed")
	}
	return p, nil
}
func (e *Engine) ResRushDiscount(r *storage.Role, build int64) bool {
	if Get(r, Key(2004, 5007)) == 0 || Get(r, 13129) == 0 || Get(r, 9129) != 0 {
		return false
	}
	p, err := readPrivate[*rushPlayer](r, resRushPlayerKey)
	if err != nil || p == nil || p.ID != r.ID || p.Account != r.Account || p.Server != Get(r, 1061) {
		return false
	}
	b := e.Config.Get("Build", build)
	row := e.Config.Get("ResRushType", Get(r, 8129))
	return b != nil && row != nil && b.N("type") == 2 && b.N("res_tid") == row.N("tid")
}
func (e *Engine) ResRushUpgradeCost(r *storage.Role, build, item, count int64) (int64, error) {
	if count < 0 {
		return 0, Deny("invalid building cost")
	}
	if count == 0 {
		return 0, nil
	}
	p, err := e.productionPropsAtWithFix(r, build, e.Sec(), 18)
	if err != nil {
		return 0, err
	}
	cut := p[-18]
	if item != 110005 {
		cut += p[215]
	}
	n := math.Floor(float64(count) * (1 - cut/1000))
	if math.IsNaN(n) || math.IsInf(n, 0) || n > 9007199254740991 {
		return 0, Deny("building cost overflow")
	}
	return max(1, int64(n)), nil
}
func (e *Engine) rushSpeed(r *storage.Role, tid int64) (int64, error) {
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") == 2 && b.N("res_tid") == tid && Get(r, Key(3020, b.N("tid"))) > 0 {
			p, err := e.productionProps(r, b.N("tid"))
			if err != nil {
				return 0, err
			}
			v := p[213]
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 9007199254740991 {
				return 0, Deny("invalid res rush speed")
			}
			return int64(v), nil
		}
	}
	return 0, nil
}
func (e *Engine) rushUnlocked(r *storage.Role, tid int64) bool {
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") == 2 && b.N("res_tid") == tid {
			return Get(r, Key(3020, b.N("tid"))) > 0
		}
	}
	return false
}
func rushSort(rows []RushScore) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Speed != rows[j].Speed {
			return rows[i].Speed > rows[j].Speed
		}
		return rows[i].RoleID < rows[j].RoleID
	})
}

// Sample is called under the world + all sampled same-server role locks. This
// version observes committed server snapshots; it does not invent past races.
func (e *Engine) ResRushSample(world *storage.Role, server int64, roles map[int64]*storage.Role) (*RushWorld, error) {
	types := e.Config.Tables["ResRushType"]
	now := e.Sec()
	if server <= 0 || now <= 0 || len(types) == 0 {
		return nil, Deny("res rush configuration unavailable")
	}
	w, err := ReadResRush(world)
	if err != nil {
		return nil, err
	}
	if w == nil {
		w = &RushWorld{Version: 1, Server: server, Born: now, Stages: map[int64]*RushStage{}, Identities: map[int64]string{}}
	}
	if w.Server != server || w.Current < 0 || w.Current >= len(types) || w.Sampled > now || w.Stages == nil || w.Identities == nil {
		return nil, Deny("invalid res rush world")
	}
	for id, r := range roles {
		if r == nil || r.ID != id || id <= 0 || r.Account == "" || Get(r, 1061) != server || Get(r, Key(2004, 5007)) == 0 {
			return nil, Deny("res rush sampled identity changed")
		}
		if old := w.Identities[id]; old != "" && old != r.Account {
			return nil, Deny("res rush role identity reused")
		}
		w.Identities[id] = r.Account
		p, er := e.rushPlayer(r)
		if er != nil {
			return nil, er
		}
		if er = writePrivate(r, resRushPlayerKey, p); er != nil {
			return nil, er
		}
		// Recompute from actual persistent production inputs, never request data.
		if er = e.ProductionDerived(r); er != nil {
			return nil, er
		}
	}
	tid := types[w.Current].N("tid")
	stage := w.Stages[tid]
	if stage != nil && stage.Closed > 0 && now >= stage.ShowEnd && w.Current+1 < len(types) {
		w.Current++
		tid = types[w.Current].N("tid")
		stage = w.Stages[tid]
	}
	if stage == nil {
		stage = &RushStage{Tid: tid, Scores: []RushScore{}}
		w.Stages[tid] = stage
	}
	if stage.Closed == 0 {
		count := int64(0)
		scores := []RushScore{}
		for _, r := range roles {
			if e.rushUnlocked(r, tid) {
				count++
				speed, er := e.rushSpeed(r, tid)
				if er != nil {
					return nil, er
				}
				scores = append(scores, RushScore{r.ID, speed, r.Account, Get(r, Key(9005, tid))})
			}
		}
		rushSort(scores)
		stage.Scores = scores
		cfg := types[w.Current]
		if stage.Opened == 0 && count >= cfg.N("open_user_count") {
			stage.Opened = now
		}
		if stage.Opened > 0 && len(scores) > 0 && scores[0].Speed >= cfg.N("over_value") {
			if cfg.N("over_value") <= 0 || cfg.N("show_time") <= 0 {
				return nil, Deny("invalid res rush stage configuration")
			}
			stage.Closed = now
			stage.ShowEnd = now + cfg.N("show_time")
		}
	}
	w.Sampled = now
	for _, r := range roles {
		if err = e.ResRushProject(w, r); err != nil {
			return nil, err
		}
	}
	if err = writePrivate(world, ResRushWorldKey, w); err != nil {
		return nil, err
	}
	return w, nil
}
func (e *Engine) ResRushProject(w *RushWorld, r *storage.Role) error {
	p, err := e.rushPlayer(r)
	if err != nil {
		return err
	}
	types := e.Config.Tables["ResRushType"]
	if p.Server != w.Server || w.Current < 0 || w.Current >= len(types) {
		return Deny("res rush projection mismatch")
	}
	cur := types[w.Current].N("tid")
	stage := w.Stages[cur]
	if stage == nil {
		return Deny("res rush stage missing")
	}
	for _, row := range types {
		id := row.N("tid")
		s := w.Stages[id]
		winner, closed, rank := int64(0), int64(0), int64(0)
		joined := false
		if s != nil {
			closed = s.Closed
			if closed > 0 && len(s.Scores) > 0 {
				winner = s.Scores[0].RoleID
			}
			for i, x := range s.Scores {
				if x.RoleID == r.ID && x.Account == r.Account {
					joined = true
					if closed > 0 {
						rank = int64(i + 1)
					}
				}
			}
		}
		r.Set(Key(10129, id), winner)
		r.Set(Key(11129, id), closed)
		r.Set(Key(12129, id), rank)
		r.Set(Key(5129, id), joined)
		r.Set(Key(7129, id), p.Compensated[id])
		r.Set(Key(3129, id), p.ServerGot[id])
		r.Set(Key(4129, id), p.Thumbs[id])
	}
	for _, row := range e.Config.Tables["ResRushTask"] {
		r.Set(Key(1129, row.N("tid")), p.Task[row.N("tid")])
	}
	for _, row := range e.Config.Tables["ResRushAchieve"] {
		r.Set(Key(2129, row.N("tid")), p.Achieve[row.N("tid")])
	}
	r.Set(8129, cur)
	r.Set(9129, stage.ShowEnd)
	r.Set(13129, !(w.Current == len(types)-1 && stage.Closed > 0 && e.Sec() >= stage.ShowEnd))
	r.Set(14129, int64(len(stage.Scores)))
	r.Set(15129, stage.Opened > 0)
	return writePrivate(r, resRushPlayerKey, p)
}
func rushOwnScore(s *RushStage, r *storage.Role) (RushScore, int64, bool) {
	if s != nil {
		for i, x := range s.Scores {
			if x.RoleID == r.ID && x.Account == r.Account {
				return x, int64(i + 1), true
			}
		}
	}
	return RushScore{}, 0, false
}
func (e *Engine) rushTaskOK(row gameconfig.Row, s *RushStage, r *storage.Role) bool {
	kind, args := Args(row["con"])
	if len(args) != 2 || gameconfig.Number(args[1]) != row.N("type") || s == nil {
		return false
	}
	target := gameconfig.Number(args[0])
	x, rank, ok := rushOwnScore(s, r)
	if kind == 166 {
		return s.Closed > 0 && ok && rank == target
	}
	if kind == 179 {
		if s.Closed > 0 {
			return ok && x.Max >= target
		}
		return s.Opened > 0 && Get(r, Key(9005, row.N("type"))) >= target
	}
	return false
}
func (e *Engine) rushGrant(r *storage.Role, a *Award, ids, counts []any) error {
	if len(ids) == 0 || len(ids) != len(counts) {
		return Deny("invalid res rush rewards")
	}
	for i, raw := range ids {
		id, n := gameconfig.Number(raw), gameconfig.Number(counts[i])
		item := e.Config.Get("Item", id)
		if item != nil && item.N("type") == 16 {
			known := false
			for _, row := range e.Config.Tables["ResRushTask"] {
				for _, x := range row.A("award") {
					if gameconfig.Number(x) == id {
						known = true
					}
				}
			}
			token := false
			for _, row := range e.Config.Tables["LeaderBubble"] {
				if row.N("need") == 0 {
					for _, x := range row.A("item") {
						if gameconfig.Number(x) == id {
							token = true
						}
					}
				}
			}
			if !known || !token || item.N("duration_time") != 0 || item.N("effect") != 0 || item.B("only_get_once") || n <= 0 || n > 9007199254740991 || Get(r, Key(13005, id)) > 9007199254740991-n || Get(r, Key(2005, id)) > 9007199254740991-n {
				return Deny("invalid res rush bubble token")
			}
			r.Set(Key(13005, id), Get(r, Key(13005, id))+n)
			r.Set(Key(2005, id), Get(r, Key(2005, id))+n)
			a.IDs = append(a.IDs, Key(13005, id))
			a.Counts = append(a.Counts, n)
		} else {
			if err := e.Grant(r, a, id, n); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *Engine) ResRushAction(world, r *storage.Role, op string, tid int64) (any, error) {
	w, err := ReadResRush(world)
	if err != nil {
		return nil, err
	}
	if w == nil || r.ID <= 0 || Get(r, 1061) != w.Server || Get(r, Key(2004, 5007)) == 0 || w.Identities[r.ID] != r.Account {
		return nil, Deny("res rush identity or module unavailable")
	}
	p, err := e.rushPlayer(r)
	if err != nil {
		return nil, err
	}
	a := NewAward()
	changed := false
	switch op {
	case "getRank":
		s := w.Stages[tid]
		if s == nil {
			return nil, Deny("res rush stage not opened")
		}
		rows := []any{}
		limit := e.Config.Constants.N("RES_RUSH_RANK_MAX_COUNT")
		if limit != 10 {
			return nil, Deny("invalid res rush rank limit")
		}
		for i, x := range s.Scores {
			if int64(i) >= limit {
				break
			}
			rows = append(rows, map[string]any{"roleId": x.RoleID, "speed": x.Speed})
		}
		return map[string]any{"rankList": rows}, nil
	case "thumbsUp", "getServerAward":
		s := w.Stages[tid]
		if s == nil || s.Closed == 0 || len(s.Scores) == 0 {
			return nil, Deny("res rush stage has no winner")
		}
		if op == "thumbsUp" {
			if p.Thumbs[tid] {
				return nil, Deny("already cheered")
			}
			err = e.rushGrant(r, a, e.Config.Constants.A("RES_RUSH_THUMBS_UP_AWARD"), e.Config.Constants.A("RES_RUSH_THUMBS_UP_AWARD_COUNT"))
			p.Thumbs[tid] = true
		} else {
			if p.ServerGot[tid] {
				return nil, Deny("server award already claimed")
			}
			row := e.Config.Get("ResRushType", tid)
			err = e.rushGrant(r, a, row.A("award"), row.A("award_count"))
			p.ServerGot[tid] = true
		}
		changed = true
	case "getTaskAward":
		row := e.Config.Get("ResRushTask", tid)
		if row == nil || p.Task[tid] || !e.rushTaskOK(row, w.Stages[row.N("type")], r) {
			return nil, Deny("task reward unavailable")
		}
		err = e.rushGrant(r, a, row.A("award"), row.A("award_count"))
		p.Task[tid] = true
		changed = true
	case "getAchieveAward":
		for _, row := range e.Config.Tables["ResRushAchieve"] {
			id := row.N("tid")
			kind, args := Args(row["con"])
			if len(args) != 2 || kind != 179 || gameconfig.Number(args[1]) != row.N("type") {
				return nil, Deny("unknown res rush achievement condition")
			}
			if w.Stages[row.N("type")] != nil && !p.Achieve[id] && Get(r, Key(9005, row.N("type"))) >= gameconfig.Number(args[0]) {
				if err = e.rushGrant(r, a, row.A("award"), row.A("award_count")); err != nil {
					return nil, err
				}
				p.Achieve[id] = true
				changed = true
			}
		}
	case "tryCompensateTaskAward":
		types := e.Config.Tables["ResRushType"]
		for i, row := range types {
			typeID := row.N("tid")
			s := w.Stages[typeID]
			if s == nil || s.Closed == 0 || i > w.Current || i == w.Current && !(i == len(types)-1 && e.Sec() >= s.ShowEnd) || p.Compensated[typeID] {
				continue
			}
			for _, task := range e.Config.Tables["ResRushTask"] {
				id := task.N("tid")
				if task.N("type") == typeID && !p.Task[id] && e.rushTaskOK(task, s, r) {
					if err = e.rushGrant(r, a, task.A("award"), task.A("award_count")); err != nil {
						return nil, err
					}
					p.Task[id] = true
				}
			}
			p.Compensated[typeID] = true
			changed = true
		}
		// This is a verified compensation check, not a displayed award response.
		if !changed {
			return map[string]any{"checked": true, "compensated": false}, nil
		}
	default:
		return nil, Deny("unknown res rush operation")
	}
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, Deny("no res rush reward available")
	}
	if err = writePrivate(r, resRushPlayerKey, p); err != nil {
		return nil, err
	}
	if err = e.ResRushProject(w, r); err != nil {
		return nil, err
	}
	return a, nil
}
func ResRushWorldAccount(server int64) string { return fmt.Sprintf("\x00system/res-rush/%d", server) }
