package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const majorHelperKey = "major-powers:helpers:v1"

type MajorHelperRow struct {
	Slave     int64  `json:"slave" msgpack:"slave"`
	Target    int64  `json:"target" msgpack:"target"`
	TUnion    string `json:"tunion" msgpack:"tunion"`
	Timestamp int64  `json:"timestamp" msgpack:"timestamp"`
	Type      int64  `json:"type" msgpack:"type"`
	Win       bool   `json:"win" msgpack:"win"`
	Claimed   bool   `json:"claimed" msgpack:"claimed"`
	Key       string `json:"key" msgpack:"-"`
}
type majorHelperState struct {
	Version                                     int
	Week, Round, Requests, Claimed, TotalClaims int64
	Used                                        map[string]bool
	Rows                                        []MajorHelperRow
}

func (e *Engine) helperState(r *storage.Role) (*majorHelperState, error) {
	s, err := readPrivate[*majorHelperState](r, majorHelperKey)
	if err != nil {
		return nil, err
	}
	week := e.majorKissWeek()
	if s == nil {
		s = &majorHelperState{Version: 1, Week: week, Requests: Get(r, 1158), Rows: []MajorHelperRow{}, Used: map[string]bool{}}
	}
	if s.Version != 1 || s.Week > week || s.Requests < 0 || s.Claimed < 0 || s.TotalClaims < 0 {
		return nil, Deny("invalid helper state")
	}
	if s.Week < week {
		s.Week = week
		s.Requests = 0
		s.Claimed = 0
		s.Rows = []MajorHelperRow{}
	}
	if s.Used == nil {
		s.Used = map[string]bool{}
	}
	if s.Rows == nil {
		s.Rows = []MajorHelperRow{}
	}
	return s, nil
}
func (e *Engine) MajorHelperSync(r *storage.Role) error {
	if Get(r, Key(2004, 5888)) == 0 && len(r.Data[majorHelperKey]) == 0 {
		return nil
	}
	s, err := e.helperState(r)
	if err != nil {
		return err
	}
	r.Set(1158, s.Requests)
	return writePrivate(r, majorHelperKey, s)
}
func (e *Engine) MajorHelperProject(r *storage.Role, p map[string]any) error {
	s, err := e.helperState(r)
	if err != nil {
		return err
	}
	p["helpers"] = s.Rows
	p["helperTimes"] = s.TotalClaims
	return nil
}
func (e *Engine) MajorHelperClaim(r *storage.Role) (any, error) {
	if r.ID <= 0 || r.Account == "" || Get(r, Key(2004, 5888)) == 0 {
		return nil, Deny("major helpers locked")
	}
	s, err := e.helperState(r)
	if err != nil {
		return nil, err
	}
	rows := e.Config.Tables["MajorPowersHelperRewards"]
	if len(rows) != 1 {
		return nil, Deny("helper reward configuration missing")
	}
	cfg := rows[0]
	if cfg.N("item_id") <= 0 || cfg.N("num") <= 0 || cfg.N("limit") <= 0 || cfg.N("limit") > 10000 {
		return nil, Deny("invalid helper reward")
	}
	remaining := cfg.N("limit") - s.Claimed
	count := int64(0)
	for i := range s.Rows {
		if !s.Rows[i].Claimed && count < remaining {
			s.Rows[i].Claimed = true
			count++
		}
	}
	if count == 0 {
		return nil, Deny("no helper reward available")
	}
	if count > 9007199254740991/cfg.N("num") || s.TotalClaims > 9007199254740991-count {
		return nil, Deny("helper reward overflow")
	}
	award := NewAward()
	if err = e.Grant(r, award, cfg.N("item_id"), count*cfg.N("num")); err != nil {
		return nil, err
	}
	s.Claimed += count
	s.TotalClaims += count
	if err = writePrivate(r, majorHelperKey, s); err != nil {
		return nil, err
	}
	return map[string]any{"awardData": award}, nil
}
func MajorHelperMasterID(world, actor *storage.Role) (int64, error) {
	w, err := ReadMajorWorld(world)
	if err != nil {
		return 0, err
	}
	b := w.Servers[Get(actor, 1061)]
	if b == nil || b.Relations == nil {
		return 0, Deny("actual major relation required")
	}
	link, ok := b.Relations.Links[actor.ID]
	if !ok || link.SlaveAccount != actor.Account || link.Slave != actor.ID || link.Master <= 0 || link.Master == actor.ID {
		return 0, Deny("actual major relation required")
	}
	return link.Master, nil
}
func (e *Engine) helperMaster(world, actor, master *storage.Role) error {
	id, err := MajorHelperMasterID(world, actor)
	if err != nil {
		return err
	}
	w, err := ReadMajorWorld(world)
	if err != nil {
		return err
	}
	b := w.Servers[Get(actor, 1061)]
	link := b.Relations.Links[actor.ID]
	if master == nil || master.ID != id || master.Account != link.MasterAccount || Get(master, 1061) != Get(actor, 1061) || !majorHasSeat(b, id) || Get(actor, Key(2004, 5888)) == 0 {
		return Deny("major helper identity changed")
	}
	return nil
}

// Local policy: strongest currently idle actual troop pool; no phantom army,
// march override, or training snapshot. Ties choose the lower soldier type.
func (e *Engine) helperBest(master *storage.Role) (WarSoldierStats, error) {
	var best WarSoldierStats
	for kind := int64(1); kind <= 4; kind++ {
		st := Get(master, Key(89041, kind))
		count := Get(master, Key(90041, kind))
		if (st != 0 && st != 8) || count <= 0 {
			continue
		}
		v, err := e.WarSoldierProjection(master, kind, count)
		if err != nil {
			return best, err
		}
		if v.Power > best.Power {
			best = v
		}
	}
	if best.Count <= 0 || best.Power <= 0 {
		return best, Deny("master has no available actual troops")
	}
	return best, nil
}
func (e *Engine) MajorHelperBest(world, actor, master *storage.Role) (any, error) {
	if err := e.helperMaster(world, actor, master); err != nil {
		return nil, err
	}
	v, err := e.helperBest(master)
	if err != nil {
		return nil, err
	}
	return map[string]any{"tid": v.Soldier, "power": v.Power}, nil
}

type MajorHelperOutcome struct {
	Data          any
	Row           MajorHelperRow
	Clear         bool
	MasterAccount string
	Node          int64
}

// Caller locks major board, public war world and every live public participant.
// Each real displacement accepts one aid attempt, win or loss. This local
// idempotency policy prevents duplicate requests creating multiple thank-yous.
func (e *Engine) MajorHelperBeat(major, public, actor, master *storage.Role, roles map[string]*storage.Role, args gameconfig.Row) (MajorHelperOutcome, error) {
	out := MajorHelperOutcome{}
	if err := e.helperMaster(major, actor, master); err != nil {
		return out, err
	}
	if args.N("masterId") != master.ID || Get(actor, Key(2004, 5006)) == 0 || Get(actor, Key(2004, 2013)) == 0 || Get(actor, 16042) != 12 {
		return out, Deny("helper collection unavailable")
	}
	unions, err := ReadUnions(public)
	if err != nil {
		return out, err
	}
	g := unions.ForRole(actor.ID)
	if g == nil || g.ID != Get(actor, 1052) {
		return out, Deny("actual requesting guild required")
	}
	if err = e.WarUnionQualification(g); err != nil {
		return out, err
	}
	if err = e.WarPublicCollectSync(public, actor, roles); err != nil {
		return out, err
	}
	w, err := readWarPublic(public)
	if err != nil {
		return out, err
	}
	n := w.Nodes[args.N("resId")]
	if n == nil || w.Round != Get(actor, 63041) || n.City != args.N("cityTid") || n.Left <= 0 || n.BeatID != actor.ID || n.BeatSequence <= 0 {
		return out, Deny("actual displaced collector required")
	}
	defender := w.Armies[n.Army]
	if defender == nil || defender.RoleID != args.N("enemyId") || defender.State != 9 || defender.End <= e.Sec() || defender.RoleID == actor.ID || defender.RoleID == master.ID {
		return out, Deny("collect defender changed")
	}
	enemy := roles[defender.Account]
	if enemy == nil || enemy.ID != defender.RoleID || Get(enemy, 63041) != w.Round || Get(master, 63041) != w.Round || Get(master, 16042) != 12 {
		return out, Deny("actual helper participants unavailable")
	}
	mg, eg := unions.ForRole(master.ID), unions.ForRole(enemy.ID)
	if mg == nil || eg == nil || mg.ID != Get(master, 1052) || eg.ID != defender.UnionID || mg.ID == eg.ID {
		return out, Deny("invalid helper guild relation")
	}
	if err = e.WarUnionQualification(mg); err != nil {
		return out, err
	}
	own, err := e.helperBest(master)
	if err != nil {
		return out, err
	}
	a, err := e.helperState(actor)
	if err != nil {
		return out, err
	}
	m, err := e.helperState(master)
	if err != nil {
		return out, err
	}
	limit := e.Config.Constants.N("MAJOR_ASSIST_COUNT")
	if limit <= 0 || a.Requests >= limit {
		return out, Deny("weekly help limit reached")
	}
	if a.Round > w.Round {
		return out, Deny("stale helper round")
	}
	if a.Round != w.Round {
		a.Round = w.Round
		a.Used = map[string]bool{}
	}
	key := fmt.Sprintf("%d:%d:%d", w.Round, n.ID, n.BeatSequence)
	if a.Used[key] {
		return out, Deny("displacement already assisted")
	}
	if len(m.Rows) >= 10000 {
		return out, Deny("helper history capacity")
	}
	// Settle elapsed collection first; the real loser receives only the already
	// collected resources, exactly as ordinary public collection does.
	delta := min(n.Left, int64(math.Floor(float64(max(int64(0), e.Sec()-defender.Arrival))*defender.Speed)))
	defender.Collected += delta
	n.Left -= delta
	defender.Arrival = e.Sec()
	n.Start = e.Sec()
	if n.Left <= 0 {
		return out, Deny("collection depleted before aid")
	}
	ot, dt := e.Config.Get("SoldierType", own.Kind), e.Config.Get("SoldierType", defender.Kind)
	if ot == nil || dt == nil {
		return out, Deny("helper soldier configuration missing")
	}
	oa := []battle.Army{{Type: own.Kind, Count: own.Count, Power: own.SinglePower, Restricts: ot.N("restrict_type"), RestrictRate: ot.N("restrict_rate")}}
	da := []battle.Army{{Type: defender.Kind, Count: defender.Stats.Count, Power: defender.Stats.SinglePower, Restricts: dt.N("restrict_type"), RestrictRate: dt.N("restrict_rate")}}
	win := battle.ArmyPower(oa, da, 0, 0) >= battle.ArmyPower(da, oa, 0, 0)
	ownLoss := min(own.Count, max(int64(1), (own.Count+9)/10))
	enemyLoss := min(max(int64(0), defender.Stats.Count-1), max(int64(1), (defender.Stats.Count+99)/100))
	if win {
		ownLoss = min(max(int64(0), own.Count-1), max(int64(1), (own.Count+99)/100))
		enemyLoss = min(defender.Stats.Count, max(int64(1), (defender.Stats.Count+9)/10))
	}
	oldEnemy := defender.Stats.Count
	defender.Stats.Count -= enemyLoss
	defender.Stats.Power = int64(float64(defender.Stats.Count) * defender.Stats.SinglePower)
	master.Set(Key(90041, own.Kind), own.Count-ownLoss)
	enemy.Set(Key(90041, defender.Kind), defender.Stats.Count)
	team := func(id int64, stats WarSoldierStats, total, loss int64) any {
		return map[string]any{"roleId": id, "power": int64(float64(total) * stats.SinglePower), "lossInfo": map[string]any{"soldierTid": stats.Soldier, "total": total, "injury": int64(0), "die": loss, "left": total - loss}}
	}
	winner := enemy.ID
	if win {
		winner = actor.ID
	}
	fight := map[string]any{"tid": n.Event, "type": int64(4), "myTeam": team(actor.ID, own, own.Count, ownLoss), "enemyTeam": team(enemy.ID, defender.Stats, oldEnemy, enemyLoss), "winRoleId": winner, "defenders": int64(0), "unionId": g.ID, "cityTid": n.City, "posTid": n.Tile, "masterId": master.ID, "award": NewAward()}
	w.Notices[enemy.Account] = append(w.Notices[enemy.Account], map[string]any{"tid": n.Event, "type": int64(4), "myTeam": fight["enemyTeam"], "enemyTeam": fight["myTeam"], "winRoleId": winner, "defenders": int64(0), "unionId": eg.ID, "cityTid": n.City, "posTid": n.Tile, "masterId": master.ID, "award": NewAward()})
	if win {
		if err = e.warPublicFinish(&w, defender, n, enemy, e.Sec(), actor.ID); err != nil {
			return out, err
		}
	} else {
		defender.Speed *= float64(defender.Stats.Count) / float64(oldEnemy)
		if defender.Speed <= 0 {
			return out, Deny("invalid surviving collector")
		}
		defender.End = e.Sec() + min(int64(math.Ceil(float64(n.Left)/defender.Speed)), max(int64(0), defender.End-e.Sec()))
		n.End = defender.End
	}
	// Actual battle event is the sole helper-record producer. No claim or query
	// creates records, and a later relation change cannot manufacture old help.
	old, er := readPrivate[*majorHelperState](master, majorHelperKey)
	if er != nil {
		return out, er
	}
	out.Clear = old != nil && old.Week != m.Week
	row := MajorHelperRow{Slave: actor.ID, Target: enemy.ID, TUnion: eg.Name, Timestamp: e.Sec() * 1000, Type: 2, Win: win, Key: fmt.Sprintf("%d:%s", actor.ID, key)}
	a.Requests++
	a.Used[key] = true
	m.Rows = append(m.Rows, row)
	actor.Set(1158, a.Requests)
	if err = writePrivate(actor, majorHelperKey, a); err != nil {
		return out, err
	}
	if err = writePrivate(master, majorHelperKey, m); err != nil {
		return out, err
	}
	if err = writePrivate(public, "war:public-collect:v1", w); err != nil {
		return out, err
	}
	out.Data = map[string]any{"masterId": master.ID, "fightInfo": fight}
	out.Row = row
	out.MasterAccount = master.Account
	out.Node = n.ID
	return out, nil
}
