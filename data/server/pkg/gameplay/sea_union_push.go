package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
)

// SeaUnionPush carries a fact, not a stale ship snapshot. Membership is checked
// against the authoritative union registry again when the connection drains it.
type SeaUnionPush struct {
	Engine                                    *Engine
	UUID                                      string
	Union, Audience, Joined, Server           int64
	OpCode                                    int
	Captain, Guard, InviteTime, Player, Count int64
}

func (p *SeaUnionPush) Refresh(shared, unions, current *storage.Role) (int, any, error) {
	if current.ID != p.Audience || Get(current, 1061) != p.Server {
		return 0, nil, nil
	}
	r, err := ReadUnions(unions)
	if err != nil {
		return 0, nil, err
	}
	g := r.ForRole(current.ID)
	if g == nil || g.ID != p.Union || g.Members[current.ID].Account != current.Account || g.Members[current.ID].Joined != p.Joined {
		return 0, nil, nil
	}
	fs, err := SeaUnionSnapshot(shared)
	if err != nil {
		return 0, nil, err
	}
	f := seaFleetByUUID(fs, p.Union, p.UUID)
	if f == nil || f.ServerID != p.Server {
		return 0, nil, nil
	}
	d := map[string]any{"uuid": f.UUID, "goldFleet": f.GoldFleet}
	switch p.OpCode {
	case 200700:
		if f.InvitedGuard != current.ID || f.InvitedTime != p.InviteTime || f.StartTime != 0 || p.Engine.Sec()*1000 >= f.InvitedTime+p.Engine.Config.Constants.N("SEA_TRADE_INVITE_FORMATION_TIME")*1000 {
			return 0, nil, nil
		}
		d["time"] = f.InvitedTime
		d["fellowType"] = f.FellowType
	case 200701:
		if !f.has(p.Player) {
			return 0, nil, nil
		}
	case 200702:
		if f.Captain != p.Captain || f.StartTime > 0 {
			return 0, nil, nil
		}
		d["appointPlayerId"] = f.AppointPlayerID
	case 200703:
		if f.StartTime == 0 || p.Engine.Sec()*1000 >= f.EndTime {
			return 0, nil, nil
		}
	case 200704:
		if current.ID != f.Captain || f.Captain != p.Captain || f.Pending == 0 {
			return 0, nil, nil
		}
		d["playerId"] = p.Player
		d["count"] = p.Count
	case 200705:
		if current.ID != f.Captain || f.Guard != p.Guard {
			return 0, nil, nil
		}
		d["fellowId"] = f.Guard
	case 200706:
		d = map[string]any{"shipRsp": f.view(current.ID, p.Engine.Sec()*1000)}
	case 200707:
		if f.Guard != current.ID || f.Guard != p.Guard {
			return 0, nil, nil
		}
		d = map[string]any{"list": []any{map[string]any{"shipRsp": f.view(current.ID, p.Engine.Sec()*1000)}}}
	case 200708:
		if f.InvitedGuard != 0 {
			return 0, nil, nil
		}
	default:
		return 0, nil, nil
	}
	return p.OpCode, d, nil
}

func SeaUnionSnapshot(shared *storage.Role) (map[int64]*SeaUnionFleet, error) {
	return readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
}

// Compare committed candidates inside the transaction; the caller publishes
// only after successful persistence. Repeated reads/appointments emit nothing.
func (e *Engine) SeaUnionChanges(before map[int64]*SeaUnionFleet, shared, unions *storage.Role) ([]SeaUnionGuardNotice, error) {
	after, err := SeaUnionSnapshot(shared)
	if err != nil {
		return nil, err
	}
	r, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	out := []SeaUnionGuardNotice{}
	dirty := false
	keys := []int64{}
	for k := range after {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, k := range keys {
		f := after[k]
		if f == nil {
			continue
		}
		g := r.Guilds[f.UnionID]
		if g == nil {
			continue
		}
		old := before[k]
		if old == nil || old.UUID != f.UUID {
			old = &SeaUnionFleet{}
		}
		depart := f.StartTime > 0 && !f.DepartureNotified
		x, _ := json.Marshal(old)
		y, _ := json.Marshal(f)
		if string(x) == string(y) && !depart {
			continue
		}
		emit := func(id int64, op int, player, count int64) {
			m, ok := g.Members[id]
			if !ok || m.Account == "" {
				return
			}
			p := &SeaUnionPush{Engine: e, UUID: f.UUID, Union: f.UnionID, Audience: id, Joined: m.Joined, Server: f.ServerID, OpCode: op, Captain: f.Captain, Guard: f.Guard, InviteTime: f.InvitedTime, Player: player, Count: count}
			out = append(out, SeaUnionGuardNotice{m.Account, op, p})
		}
		for id := range g.Members {
			emit(id, 200706, 0, 0)
			if old.Captain != f.Captain && f.Captain > 0 {
				emit(id, 200702, 0, 0)
			}
			if depart && e.Sec()*1000 < f.EndTime {
				emit(id, 200703, 0, 0)
			}
			if old.InvitedGuard > 0 && f.InvitedGuard == 0 && f.Guard == old.Guard {
				emit(id, 200708, 0, 0)
			}
		}
		if f.InvitedGuard > 0 && (old.InvitedGuard != f.InvitedGuard || old.InvitedTime != f.InvitedTime) {
			emit(f.InvitedGuard, 200700, 0, 0)
		}
		if f.Guard > 0 && old.Guard != f.Guard {
			emit(f.Captain, 200705, 0, 0)
			emit(f.Guard, 200707, 0, 0)
		}
		for id := range g.Members {
			if f.has(id) && !old.has(id) {
				for recipient := range g.Members {
					emit(recipient, 200701, id, 0)
				}
			}
			if n := f.Donate[id] - old.Donate[id]; n > 0 {
				emit(f.Captain, 200704, id, n)
			}
		}
		if depart {
			f.DepartureNotified = true
			dirty = true
		}
	}
	if dirty {
		if err := writePrivate(shared, seaUnionKey, after); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (e *Engine) SeaUnionTimerNeeded(shared, unions *storage.Role) (bool, error) {
	fs, err := SeaUnionSnapshot(shared)
	if err != nil {
		return false, err
	}
	r, err := ReadUnions(unions)
	if err != nil {
		return false, err
	}
	for _, f := range fs {
		if f == nil {
			continue
		}
		g := r.Guilds[f.UnionID]
		if g == nil || g.Members[f.Captain].ID == 0 {
			continue
		}
		if f.StartTime > 0 && !f.DepartureNotified {
			return true, nil
		}
		if f.StartTime == 0 && f.Captain > 0 && e.Sec()*1000 >= f.PrepareTime+e.Config.Constants.N("SEA_TRADE_SIGN_TIME")*1000 {
			// fs is a decoded, private read projection. Refused legacy fleets
			// must not force an unchanged storage transaction every five seconds.
			if err := e.seaUnionDepart(f, g); err != nil {
				if IsRefusal(err) {
					continue
				}
				return false, err
			}
			return true, nil
		}
	}
	return false, nil
}

func (e *Engine) AdvanceSeaUnionFleets(shared, unions *storage.Role) error {
	fs, err := SeaUnionSnapshot(shared)
	if err != nil {
		return err
	}
	r, err := ReadUnions(unions)
	if err != nil {
		return err
	}
	keys := []int64{}
	for k := range fs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	advanced := 0
	for _, k := range keys {
		f := fs[k]
		if f == nil || f.StartTime > 0 || f.Captain == 0 || e.Sec()*1000 < f.PrepareTime+e.Config.Constants.N("SEA_TRADE_SIGN_TIME")*1000 {
			continue
		}
		g := r.Guilds[f.UnionID]
		if g == nil {
			continue
		}
		// A malformed legacy manifest must not retain partial Shares/List writes
		// merely because another fleet in this batch successfully departs.
		raw, cloneErr := json.Marshal(f)
		if cloneErr != nil {
			return cloneErr
		}
		candidate := new(SeaUnionFleet)
		if cloneErr = json.Unmarshal(raw, candidate); cloneErr != nil {
			return cloneErr
		}
		if err = e.seaUnionDepart(candidate, g); err != nil {
			if IsRefusal(err) {
				continue
			}
			return err
		}
		fs[k] = candidate
		advanced++
		if advanced >= 64 {
			break
		}
	}
	if advanced == 0 {
		return nil
	}
	return writePrivate(shared, seaUnionKey, fs)
}
