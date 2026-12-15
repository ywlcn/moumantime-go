package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// Local v1: UTC+8 day-end revenue from observed, durable state. Consecutive
// unchanged days are a range; no historical day is inferred before enrollment.
type MajorDailySnapshot struct {
	Amount   int64
	Params   [3]int64
	MasterID int64
}
type MajorDailyRange struct {
	From, To int64
	Snapshot MajorDailySnapshot
}
type MajorDailyActor struct {
	Account        string
	RoleID, Server int64
	Current        MajorDailySnapshot
	Pending        []MajorDailyRange
	ClaimedDay     int64
	Last           MajorDailySnapshot
}
type MajorDailyState struct {
	Version int
	Day     int64
	Actors  map[int64]*MajorDailyActor
}

func (e *Engine) majorDailyPrepare(b *MajorBoard, actor *storage.Role) error {
	day := (e.Sec() + 28800) / 86400
	if day <= 0 {
		return Deny("invalid major daily time")
	}
	if b.Daily == nil {
		b.Daily = &MajorDailyState{Version: 1, Day: day, Actors: map[int64]*MajorDailyActor{}}
	}
	d := b.Daily
	if d.Version != 1 || d.Day <= 0 || d.Day > day || d.Actors == nil {
		return Deny("unsupported major daily state")
	}
	if day > d.Day {
		for id, a := range d.Actors {
			if a == nil || a.RoleID != id || a.Account == "" || a.Server <= 0 {
				return Deny("invalid major daily identity")
			}
			if a.Current.Amount <= 0 {
				continue
			}
			if len(a.Pending) > 0 && a.Pending[len(a.Pending)-1].To == d.Day-1 && a.Pending[len(a.Pending)-1].Snapshot == a.Current {
				a.Pending[len(a.Pending)-1].To = day - 1
			} else {
				// No expiry or hard queue cap: a cap here would also prevent claim
				// from draining a full queue. One range covers any unchanged span.
				a.Pending = append(a.Pending, MajorDailyRange{From: d.Day, To: day - 1, Snapshot: a.Current})
			}
		}
		d.Day = day
	}
	if actor != nil {
		a := d.Actors[actor.ID]
		if a == nil {
			d.Actors[actor.ID] = &MajorDailyActor{Account: actor.Account, RoleID: actor.ID, Server: Get(actor, 1061), Pending: []MajorDailyRange{}}
		} else if a.Account != actor.Account || a.RoleID != actor.ID || a.Server != Get(actor, 1061) {
			return Deny("major daily identity changed")
		}
	}
	return nil
}

func (e *Engine) majorDailyRefresh(b *MajorBoard, roles map[int64]*storage.Role) error {
	if b.Daily == nil {
		return nil
	}
	base := int64(-1)
	if len(b.Seats) != 10 {
		return Deny("invalid major daily board")
	}
	constant, ok := e.Config.Constants["MAJOR_PLAYER_SLAVE_REWARD_NUM"].(string)
	if !ok {
		return Deny("major base revenue configuration missing")
	}
	for _, part := range strings.Split(constant, ";") {
		pair := strings.Split(part, "|")
		if len(pair) != 2 {
			return Deny("invalid major base revenue configuration")
		}
		tid, err := strconv.ParseInt(pair[0], 10, 64)
		if err != nil {
			return Deny("invalid major base tier")
		}
		n, err := strconv.ParseInt(pair[1], 10, 64)
		if err != nil || n < 0 {
			return Deny("invalid major base revenue")
		}
		if tid == b.Seats[len(b.Seats)-1].Tid {
			base = n
		}
	}
	if base < 0 {
		return Deny("major base revenue missing")
	}
	seats := map[int64]MajorSeat{}
	for _, s := range b.Seats {
		if s.Occupier > 0 {
			seats[s.Occupier] = s
		}
	}
	for _, a := range b.Daily.Actors {
		snap := MajorDailySnapshot{Amount: base}
		if seat, ok := seats[a.RoleID]; ok {
			owner := roles[a.RoleID]
			if owner == nil || owner.Account != a.Account || owner.ID != a.RoleID || Get(owner, 1061) != a.Server {
				return Deny("major daily seat identity changed")
			}
			cfg := e.Config.Get("MajorPowersSeat", seat.Tid)
			if cfg == nil || cfg.N("master_revenue") < 0 {
				return Deny("major master revenue missing")
			}
			snap = MajorDailySnapshot{Amount: cfg.N("master_revenue"), Params: [3]int64{seat.Index, seat.Tid, 1}}
		} else if b.Relations != nil {
			if rel, ok := b.Relations.Links[a.RoleID]; ok && rel.SlaveAccount == a.Account {
				if seat, ok := seats[rel.Master]; ok {
					master := roles[rel.Master]
					if master == nil || master.ID != rel.Master || master.Account != rel.MasterAccount || Get(master, 1061) != a.Server {
						return Deny("major daily master identity changed")
					}
					cfg := e.Config.Get("MajorPowersSeat", seat.Tid)
					if cfg == nil || cfg.N("slave_revenue") < 0 {
						return Deny("major follower revenue missing")
					}
					snap = MajorDailySnapshot{Amount: cfg.N("slave_revenue"), Params: [3]int64{seat.Index, seat.Tid, 0}, MasterID: rel.Master}
				}
			}
		}
		if snap.Amount > 9007199254740991 {
			return Deny("major daily revenue overflow")
		}
		a.Current = snap
	}
	return nil
}

func majorDailyProject(b *MajorBoard, actor *storage.Role, p map[string]any) string {
	p["claimed"], p["lastClaimNum"], p["lastParams"] = true, int64(0), []int64{0, 0, 0}
	p["lastMasterId"] = int64(0)
	if b.Daily == nil {
		return ""
	}
	a := b.Daily.Actors[actor.ID]
	if a == nil || a.Account != actor.Account || a.Server != Get(actor, 1061) {
		return ""
	}
	if len(a.Pending) == 0 {
		p["lastClaimNum"], p["lastParams"] = a.Last.Amount, a.Last.Params[:]
		p["lastMasterId"] = a.Last.MasterID
		return ""
	}
	h := a.Pending[0]
	p["claimed"], p["lastClaimNum"], p["lastParams"] = false, h.Snapshot.Amount, h.Snapshot.Params[:]
	p["lastMasterId"] = h.Snapshot.MasterID
	return fmt.Sprintf("%d:%d:%d", a.Server, a.RoleID, h.From)
}

func MajorDailyProjection(world, actor *storage.Role) (map[string]any, string, error) {
	w, err := ReadMajorWorld(world)
	if err != nil {
		return nil, "", err
	}
	b := w.Servers[Get(actor, 1061)]
	if b == nil {
		return nil, "", Deny("major daily board unavailable")
	}
	p := map[string]any{}
	key := majorDailyProject(b, actor, p)
	return p, key, nil
}

// The caller holds only this server world and the authenticated actor. Frozen
// identities/rates live in world state; no all-player transaction is required.
func (e *Engine) MajorDaily(world, actor *storage.Role, claim bool) (map[string]any, string, error) {
	server := Get(actor, 1061)
	if actor.ID <= 0 || actor.Account == "" || server <= 0 || Get(actor, Key(2004, 5888)) == 0 {
		return nil, "", Deny("major daily locked")
	}
	w, err := ReadMajorWorld(world)
	if err != nil {
		return nil, "", err
	}
	b := w.Servers[server]
	if b == nil || b.Version != 1 {
		return nil, "", Deny("load major board first")
	}
	if b.Daily == nil || b.Daily.Actors[actor.ID] == nil {
		return nil, "", Deny("load major daily state first")
	}
	identity := b.Daily.Actors[actor.ID]
	if identity.Account != actor.Account || identity.RoleID != actor.ID || identity.Server != server {
		return nil, "", Deny("major daily identity changed")
	}
	if err = e.majorDailyPrepare(b, nil); err != nil {
		return nil, "", err
	}
	p, err := majorPlayer(actor)
	if err != nil {
		return nil, "", err
	}
	key := majorDailyProject(b, actor, p)
	if claim {
		a := b.Daily.Actors[actor.ID]
		if key == "" || len(a.Pending) == 0 {
			return nil, "", Deny("major daily reward unavailable")
		}
		h := a.Pending[0]
		if h.From <= a.ClaimedDay || h.From > h.To || h.To >= b.Daily.Day || h.Snapshot.Amount <= 0 {
			return nil, "", Deny("invalid major daily receipt")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 150001, h.Snapshot.Amount); err != nil {
			return nil, "", err
		}
		a.ClaimedDay, a.Last = h.From, h.Snapshot
		a.Pending[0].From++
		if a.Pending[0].From > a.Pending[0].To {
			a.Pending = a.Pending[1:]
		}
		p = map[string]any{"awardData": award}
	}
	if err = writePrivate(world, MajorPowersWorldKey, w); err != nil {
		return nil, "", err
	}
	return p, key, nil
}
