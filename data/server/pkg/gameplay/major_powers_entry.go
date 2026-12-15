package gameplay

import (
	"fmt"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const MajorPowersWorldKey = "major-powers:entry:v1"
const MajorPowersPlayerKey = "major-powers:player:v1"

type MajorSeat struct {
	Index    int64   `json:"index" msgpack:"index"`
	Tid      int64   `json:"tid" msgpack:"tid"`
	Occupier int64   `json:"occupier" msgpack:"occupier"`
	Slave    int64   `json:"slave" msgpack:"slave"`
	Titles   []int64 `json:"titles" msgpack:"titles"`
}
type MajorBoard struct {
	Version   int
	Sequence  int64
	Seats     []MajorSeat
	Relations *MajorRelations
	Daily     *MajorDailyState
}
type MajorWorld struct{ Servers map[int64]*MajorBoard }

func ReadMajorWorld(r *storage.Role) (*MajorWorld, error) {
	w, err := readPrivate[*MajorWorld](r, MajorPowersWorldKey)
	if w == nil {
		w = &MajorWorld{}
	}
	if w.Servers == nil {
		w.Servers = map[int64]*MajorBoard{}
	}
	return w, err
}
func MajorRequiredIDs(w *storage.Role, server, actor, other int64) ([]int64, error) {
	world, err := ReadMajorWorld(w)
	if err != nil {
		return nil, err
	}
	ids := map[int64]bool{actor: true}
	if other > 0 {
		ids[other] = true
	}
	if b := world.Servers[server]; b != nil {
		for _, s := range b.Seats {
			if s.Occupier > 0 {
				ids[s.Occupier] = true
			}
		}
		majorRelationIDs(b, actor, other, func(id int64) {
			if id > 0 {
				ids[id] = true
			}
		})
	}
	out := []int64{}
	for id := range ids {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}
func (e *Engine) majorHonors(r *storage.Role) ([]int64, *big.Int, error) {
	titles := []int64{}
	rate := big.NewInt(1000)
	for _, row := range e.Config.Tables["LeaderTitle"] {
		tid := row.N("tid")
		if Get(r, Key(12003, tid)) < e.Sec() {
			continue
		}
		kind := e.Config.Get("LeaderTitleType", row.N("type"))
		if kind == nil {
			return nil, nil, Deny("major title type missing")
		}
		if kind.N("major_rate") < 0 {
			return nil, nil, Deny("invalid major title rate")
		}
		titles = append(titles, tid)
		rate.Add(rate, big.NewInt(kind.N("major_rate")))
	}
	sort.Slice(titles, func(i, j int) bool { return titles[i] < titles[j] })
	power := Get(r, 24001)
	// Role.Attributes is decoded through JSON float64; refuse unsafe inputs
	// before multiplication rather than claim precision already lost in storage.
	if power < 0 || power > 9007199254740991 {
		return nil, nil, Deny("invalid historical prosperity")
	}
	return titles, new(big.Int).Mul(big.NewInt(power), rate), nil
}
func majorPlayer(r *storage.Role) (map[string]any, error) {
	p, err := readPrivate[map[string]any](r, MajorPowersPlayerKey)
	if err != nil {
		return nil, err
	}
	if p == nil {
		p = map[string]any{}
	}
	defaults := map[string]any{"onlyUnion": false, "slaves": []any{}, "applyBeSlave": []any{}, "maxSlaves": 0, "helpers": []any{}, "helperTimes": int64(0), "battleLogs": []any{}, "firstOccupied": false, "firstLeaveMaster": true, "leaveSlaveTs": int64(0), "decree": int64(0), "claimed": true, "lastClaimNum": int64(0), "lastParams": []int64{0, 0, 0}}
	for k, v := range defaults {
		if _, ok := p[k]; !ok {
			p[k] = v
		}
	}
	return p, nil
}
func majorLog(p map[string]any, log map[string]any, cap int64) {
	rows, _ := p["battleLogs"].([]any)
	rows = append(rows, log)
	if int64(len(rows)) > cap {
		rows = rows[len(rows)-int(cap):]
	}
	p["battleLogs"] = rows
}

// Local version 1: ten fixed same-server seats, ascending tiers 2..11.
// Exact integer comparison avoids rounding the title-adjusted prosperity; ties defend.
func (e *Engine) MajorPowersEntry(worldRole, actor *storage.Role, roles map[int64]*storage.Role, op string, index, other int64) (any, error) {
	server := Get(actor, 1061)
	if actor.ID <= 0 || actor.Account == "" || server <= 0 || roles[actor.ID] != actor {
		return nil, Deny("invalid major identity")
	}
	if Get(actor, Key(2004, 5888)) == 0 {
		return nil, Deny("major powers locked")
	}
	w, err := ReadMajorWorld(worldRole)
	if err != nil {
		return nil, err
	}
	b := w.Servers[server]
	if b == nil {
		b = &MajorBoard{Version: 1, Seats: []MajorSeat{}}
		for i := int64(1); i <= 10; i++ {
			if e.Config.Get("MajorPowersSeat", i+1) == nil {
				return nil, Deny("major seat configuration missing")
			}
			b.Seats = append(b.Seats, MajorSeat{Index: i, Tid: i + 1, Titles: []int64{}})
		}
		w.Servers[server] = b
	}
	if b.Version != 1 || len(b.Seats) != 10 {
		return nil, Deny("unsupported major board")
	}
	seen := map[int64]bool{}
	for i := range b.Seats {
		s := &b.Seats[i]
		if s.Index != int64(i+1) || s.Tid != int64(i+2) {
			return nil, Deny("invalid major seat layout")
		}
		s.Titles = []int64{}
		if s.Occupier == 0 {
			continue
		}
		r := roles[s.Occupier]
		if r == nil || r.ID != s.Occupier || Get(r, 1061) != server || r.Account == "" {
			return nil, Deny("major occupant identity unavailable")
		}
		if seen[r.ID] {
			return nil, Deny("duplicate major seat")
		}
		seen[r.ID] = true
		titles, _, er := e.majorHonors(r)
		if er != nil {
			return nil, er
		}
		s.Titles = titles
		s.Slave = Get(r, 9158)
	}
	if op == "kiss" {
		return e.majorKiss(actor, b)
	}
	if err = e.MajorProgressSettle(b, roles); err != nil {
		return nil, err
	}
	if err = e.MajorDecreeRefreshCounter(worldRole, actor); err != nil {
		return nil, err
	}
	if err = e.majorDailyPrepare(b, actor); err != nil {
		return nil, err
	}
	if err = e.majorDailyRefresh(b, roles); err != nil {
		return nil, err
	}
	p, err := majorPlayer(actor)
	if err != nil {
		return nil, err
	}
	p = majorRelationsProject(b, actor.ID, p)
	if err = e.MajorHelperProject(actor, p); err != nil {
		return nil, err
	}
	dailyKey := majorDailyProject(b, actor, p)
	if op == "load" {
		var visit any
		if other > 0 {
			target := roles[other]
			if target == nil || target.ID != other || Get(target, 1061) != server {
				return nil, Deny("major visitor unavailable")
			}
			tp, er := majorPlayer(target)
			if er != nil {
				return nil, er
			}
			tp = majorRelationsProject(b, target.ID, tp)
			_, applied := majorRelationState(b).Applications[target.ID][actor.ID]
			visit = map[string]any{"slaves": tp["slaves"], "master": majorRelationState(b).Links[target.ID].Master, "applied": applied, "sameGroup": true, "have": true, "decree": tp["decree"]}
		}
		if err = writePrivate(worldRole, MajorPowersWorldKey, w); err != nil {
			return nil, err
		}
		decrees, er := MajorDecreeList(worldRole, actor, e.Sec())
		if er != nil {
			return nil, er
		}
		return map[string]any{"seats": b.Seats, "data": p, "decrees": decrees, "servers": []int64{server}, "visit": visit, "dailyKey": dailyKey}, nil
	}
	if op != "battle" || index < 1 || index > 10 || other < 0 || other == actor.ID {
		return nil, Deny("invalid major battle")
	}
	if majorRelationState(b).Links[actor.ID].Master != 0 {
		return nil, Deny("major follower cannot occupy a seat")
	}
	sec := (e.Sec() + 28800) % 86400
	if sec >= 23*3600+55*60 || sec < 5*60 {
		return nil, Deny("major seats settling")
	}
	seat := &b.Seats[index-1]
	if seat.Occupier != other {
		return nil, Deny("major target changed")
	}
	myTitles, myPower, err := e.majorHonors(actor)
	if err != nil {
		return nil, err
	}
	if myPower.Sign() <= 0 {
		return nil, Deny("major prosperity unavailable")
	}
	enemyTitles := []int64{}
	win := other == 0
	var target *storage.Role
	var tp map[string]any
	if other > 0 {
		target = roles[other]
		if target == nil || Get(target, 1061) != server {
			return nil, Deny("major target unavailable")
		}
		var enemyPower *big.Int
		enemyTitles, enemyPower, err = e.majorHonors(target)
		if err != nil {
			return nil, err
		}
		win = myPower.Cmp(enemyPower) > 0
		tp, err = majorPlayer(target)
		if err != nil {
			return nil, err
		}
	}
	if win {
		for i := range b.Seats {
			if b.Seats[i].Occupier == actor.ID {
				b.Seats[i].Occupier = 0
				b.Seats[i].Titles = []int64{}
				b.Seats[i].Slave = 0
			}
		}
		seat.Occupier = actor.ID
		seat.Titles = myTitles
		seat.Slave = Get(actor, 9158)
		actor.Set(4158, true)
		if target != nil {
			target.Set(4158, false)
		}
		if first, _ := p["firstOccupied"].(bool); !first {
			p["firstOccupied"] = true
			p["decree"] = min(e.Config.Constants.N("MAJOR_ADD_DECREE_MAX"), gameconfig.Number(p["decree"])+e.Config.Constants.N("MAJOR_PLAYER_FIRST_OCCUPY_REWARD_DECREE"))
		}
	}
	log := map[string]any{"attacker": actor.ID, "defender": other, "target": other, "index": index, "tid": seat.Tid, "win": win, "timestamp": e.Sec() * 1000}
	cap := e.Config.Constants.N("MAJOR_POWERS_MAX_BATTLE_LOG")
	if cap <= 0 || cap > 100 {
		return nil, Deny("major log limit missing")
	}
	if target != nil {
		b.Sequence++
		log["eventId"] = b.Sequence
		majorLog(p, log, cap)
	}
	if target != nil {
		majorLog(tp, log, cap)
		if err = writePrivate(target, MajorPowersPlayerKey, tp); err != nil {
			return nil, err
		}
	}
	if err = e.majorDailyRefresh(b, roles); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, MajorPowersPlayerKey, p); err != nil {
		return nil, err
	}
	if err = writePrivate(worldRole, MajorPowersWorldKey, w); err != nil {
		return nil, err
	}
	if err = e.MajorProgressSettle(b, roles); err != nil {
		return nil, err
	}
	return map[string]any{"win": win, "index": index, "target": other, "myHonors": myTitles, "targetHonors": enemyTitles, "logList": p["battleLogs"]}, nil
}

func MajorLogs(r *storage.Role) ([]any, error) {
	p, err := majorPlayer(r)
	if err != nil {
		return nil, err
	}
	logs, _ := p["battleLogs"].([]any)
	return logs, nil
}

func MajorBoardAccount(server int64) string { return fmt.Sprintf("\x00system/major-powers/%d", server) }
