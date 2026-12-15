package gameplay

import (
	"math"
	"shiguang/pkg/storage"
	"time"
)

const skyBattleMotionKey = "sky-battle:motion:v1"

type SkyBattlePosition struct {
	X, Y, Credit               float64
	Time, ClientTime, BudgetMS int64
	Birth                      bool
}
type SkyBattleMotion struct {
	Period    int64
	Positions map[int64]*SkyBattlePosition
}

func SkyBattleMotionPeriod(shared *storage.Role) (int64, error) {
	period := int64(0)
	for _, key := range []string{skyBattleMotionKey, skyBattleMotionKey + ":final"} {
		v, err := readPrivate[*SkyBattleMotion](shared, key)
		if err != nil {
			return 0, err
		}
		if v != nil && v.Period > period {
			period = v.Period
		}
	}
	if period == 0 {
		return 0, Deny("sky battle motion missing")
	}
	return period, nil
}
func (e *Engine) skyBattleNowMS() int64 {
	if e.Now != nil {
		return e.Now().UnixMilli()
	}
	return time.Now().UnixMilli()
}
func (e *Engine) skyBattleMotion(shared *storage.Role) (*SkyBattleMotion, error) {
	p, _, _ := e.activityPeriod()
	v, err := readPrivate[*SkyBattleMotion](shared, e.skyBattleStateKey(skyBattleMotionKey))
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != p {
		v = &SkyBattleMotion{Period: p, Positions: map[int64]*SkyBattlePosition{}}
	}
	return v, nil
}
func skyBattlePositionView(p *SkyBattlePosition) map[string]any {
	return map[string]any{"x": p.X, "y": p.Y, "time": p.Time, "birth": p.Birth}
}
func (e *Engine) skyBattleRoomPosition(shared *storage.Role, team int64, index int) (any, error) {
	v, err := e.skyBattleMotion(shared)
	if err != nil {
		return nil, err
	}
	p := v.Positions[team]
	if p == nil {
		now := e.skyBattleNowMS()
		p = &SkyBattlePosition{X: float64(350 + index%4*400), Y: float64(800 + index/4*400), Time: now, BudgetMS: now, Credit: 80, Birth: true}
		v.Positions[team] = p
		if err = writePrivate(shared, e.skyBattleStateKey(skyBattleMotionKey), v); err != nil {
			return nil, err
		}
	}
	return skyBattlePositionView(p), nil
}

type SkyBattlePositionNotice struct {
	Engine                        *Engine
	World                         string
	Room, Team, Period, Recipient int64
}

func (n *SkyBattlePositionNotice) SharedAccount() string { return n.World }
func (n *SkyBattlePositionNotice) Refresh(shared *storage.Role) (int, any, error) {
	p, err := n.Engine.skyBattlePresence(shared)
	if err != nil {
		return 0, nil, err
	}
	if p.Period != n.Period || !n.Engine.skyBattleFightWindow() {
		return 0, nil, nil
	}
	visit := p.Players[n.Recipient]
	if visit == nil || visit.Room != n.Room || n.Engine.skyBattleNowMS()-visit.LastSeen > 30000 {
		return 0, nil, nil
	}
	motion, err := n.Engine.skyBattleMotion(shared)
	if err != nil {
		return 0, nil, err
	}
	pos := motion.Positions[n.Team]
	if pos == nil {
		return 0, nil, nil
	}
	floor := int64(1)
	book, er := readPrivate[*SkyBattleRoomBook](shared, n.Engine.skyBattleStateKey(skyBattleRoomKey))
	if er != nil {
		return 0, nil, er
	}
	if book != nil {
		for _, room := range book.Rooms {
			for _, entry := range room.Teams {
				if entry.Team.ID == n.Team {
					floor = entry.Floor
				}
			}
		}
	}
	return 2760120, map[string]any{"activityId": SkyBattleActivityID, "roomId": n.Room, "floor": floor, "teams": []any{map[string]any{"teamId": n.Team, "position": skyBattlePositionView(pos)}}}, nil
}
func (e *Engine) SkyBattleMove(shared, actor *storage.Role, activity int64, x, y float64, clientTime int64, birth bool) (any, map[int64]string, int64, int64, error) {
	deny := func(s string) (any, map[int64]string, int64, int64, error) { return nil, nil, 0, 0, Deny(s) }
	if activity != SkyBattleActivityID || Get(actor, Key(2004, 8029)) == 0 || !e.skyBattleFightWindow() || birth {
		return deny("sky battle move unavailable")
	}
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) || x < float64(e.Config.Constants.N("SKY_BATTLE_MAP_LEFT")) || x > float64(e.Config.Constants.N("SKY_BATTLE_MAP_RIGHT")) || y < float64(e.Config.Constants.N("SKY_BATTLE_MAP_TOP")) || y > float64(e.Config.Constants.N("SKY_BATTLE_MAP_BOTTOM")) {
		return deny("sky battle position outside map")
	}
	p, err := e.skyBattlePresence(shared)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	team := w.Teams[w.Membership[actor.ID]]
	visit := p.Players[actor.ID]
	if team == nil || team.Controller != actor.ID || visit == nil || visit.Spectating || visit.Team != team.ID || visit.Target != team.ID {
		return deny("sky battle room controller required")
	}
	combat, er := e.skyBattleCombat(shared)
	if er != nil {
		return nil, nil, 0, 0, er
	}
	if skyCombatTeam(combat, team.ID).Until > e.skyBattleNowMS() {
		return deny("sky battle move during combat")
	}
	motion, err := e.skyBattleMotion(shared)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	pos := motion.Positions[team.ID]
	if pos == nil {
		return deny("sky battle position missing")
	}
	now := e.skyBattleNowMS()
	if clientTime <= 0 || clientTime <= pos.ClientTime || clientTime < now-30000 || clientTime > now+30000 || now < pos.BudgetMS {
		return deny("sky battle stale position")
	}
	// Exact original client speed is 400 map units/sec. Server token budget permits
	// at most two seconds of accumulated motion; no per-packet tolerance refill.
	credit := math.Min(800, pos.Credit+float64(now-pos.BudgetMS)*0.4)
	distance := math.Hypot(x-pos.X, y-pos.Y)
	if distance > credit+1e-6 {
		return deny("sky battle movement exceeds elapsed time")
	}
	pos.X = x
	pos.Y = y
	pos.Credit = math.Max(0, credit-distance)
	pos.BudgetMS = now
	pos.ClientTime = clientTime
	pos.Time = max(now, pos.Time+1)
	pos.Birth = false
	visit.LastSeen = now
	p.ControllerSeen[team.ID] = now
	if err = writePrivate(shared, e.skyBattleStateKey(skyBattleMotionKey), motion); err != nil {
		return nil, nil, 0, 0, err
	}
	if err = writePrivate(shared, e.skyBattleStateKey(skyBattlePresenceKey), p); err != nil {
		return nil, nil, 0, 0, err
	}
	accounts := map[int64]string{}
	for id, v := range p.Players {
		if v.Room == visit.Room && now-v.LastSeen <= 30000 {
			acc := v.Account
			if acc == "" {
				for _, t := range w.Teams {
					for _, m := range t.Members {
						if m.PlayerID == id {
							acc = m.Account
						}
					}
				}
			}
			if acc != "" {
				accounts[id] = acc
			}
		}
	}
	return map[string]any{"position": skyBattlePositionView(pos)}, accounts, visit.Room, team.ID, nil
}
