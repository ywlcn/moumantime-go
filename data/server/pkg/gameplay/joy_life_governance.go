package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type JoyLifeCampOffice struct {
	LeaderID, MinorID, AppointMS                     int64
	MajorPlace, MinorPlace, MajorMarkMS, MinorMarkMS int64
	View                                             map[string]any
}
type JoyLifeGovernance struct {
	Period int64
	Camps  map[int64]*JoyLifeCampOffice
}

func joyGovernanceKey(server int64) string { return fmt.Sprintf("joy-life:governance:v1:%d", server) }
func (e *Engine) joyGovernance(world *storage.Role, server int64) (*JoyLifeGovernance, error) {
	v, err := readPrivate[*JoyLifeGovernance](world, joyGovernanceKey(server))
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if v == nil || v.Period != start {
		v = &JoyLifeGovernance{Period: start, Camps: map[int64]*JoyLifeCampOffice{}}
	}
	if v.Camps == nil {
		v.Camps = map[int64]*JoyLifeCampOffice{}
	}
	return v, nil
}
func (e *Engine) JoyLifeGovernanceCommand(world, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []string, []string, error) {
	// The mount operation supplies the same eligibility and coherent allocation boundary.
	p, err := e.joyLifePractice(actor)
	if err != nil {
		return nil, nil, nil, err
	}
	_, changed, err := e.JoyLifeMountCommand(world, actor, roles, "getMajorUser", gameconfig.Row{"activityId": args.N("activityId"), "campId": p.SectID})
	if err != nil {
		return nil, nil, nil, err
	}
	server := Get(actor, 1061)
	w, err := e.joyMountWorld(world, server)
	if err != nil {
		return nil, nil, nil, err
	}
	if op == "getCampServer" {
		unions, er := ReadUnions(world)
		if er != nil {
			return nil, nil, nil, er
		}
		camps := []any{}
		for camp := int64(1); camp <= 4; camp++ {
			seen := map[int64]bool{}
			list := []any{}
			ids := []int64{}
			for id, m := range w.Members {
				if m.Sect == camp {
					ids = append(ids, id)
				}
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			for _, id := range ids {
				u := unions.ForRole(id)
				if u == nil || seen[u.ID] {
					continue
				}
				seen[u.ID] = true
				list = append(list, map[string]any{"unionId": u.ID, "unionName": u.Name, "serverId": server})
			}
			camps = append(camps, map[string]any{"campId": camp, "campUnionTempList": list})
		}
		return map[string]any{"camp": camps}, changed, nil, nil
	}
	own := w.Members[actor.ID]
	if own == nil {
		return nil, nil, nil, Deny("enter faction mount first")
	}
	book, err := e.joyGovernance(world, server)
	if err != nil {
		return nil, nil, nil, err
	}
	office := book.Camps[own.Sect]
	if office == nil {
		office = &JoyLifeCampOffice{}
		book.Camps[own.Sect] = office
	}
	members := []*JoyLifeMountMember{}
	var leader *JoyLifeMountMember
	for _, m := range w.Members {
		if m.Sect == own.Sect {
			members = append(members, m)
			if m.Rank == 1 {
				leader = m
			}
		}
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Rank < members[j].Rank })
	if leader == nil {
		return nil, nil, nil, Deny("faction leader unavailable")
	}
	dirty := false
	if office.LeaderID != leader.ID {
		office.LeaderID = leader.ID
		office.MinorID = 0
		office.MajorPlace, office.MinorPlace, office.MajorMarkMS, office.MinorMarkMS = 0, 0, 0, 0
		office.AppointMS = 0
		dirty = true
	}
	if minor := w.Members[office.MinorID]; office.MinorID != 0 && (minor == nil || minor.Sect != own.Sect || minor.ID == leader.ID) {
		office.MinorID = 0
		office.MinorPlace, office.MinorMarkMS = 0, 0
		dirty = true
	}
	if op == "appointMinorUser" {
		id := args.N("minorUserId")
		if actor.ID != leader.ID {
			return nil, nil, nil, Deny("faction leader permission required")
		}
		if id == office.MinorID {
			return nil, nil, nil, Deny("faction office already in requested state")
		}
		if office.AppointMS > 0 && e.joyLifeNowMS() < office.AppointMS+60000 {
			return nil, nil, nil, Deny("faction appointment cooldown")
		}
		if id != 0 {
			target := w.Members[id]
			if target == nil || target.Sect != own.Sect || id == leader.ID {
				return nil, nil, nil, Deny("invalid deputy candidate")
			}
		}
		office.MinorID = id
		office.MinorPlace, office.MinorMarkMS = 0, 0
		office.AppointMS = e.joyLifeNowMS()
		dirty = true
	} else if op == "markPlace" {
		place := args.N("placeId")
		row := e.joyLifeConfig("JoylifePvpPlace", "id", place)
		if place < 5 || row == nil {
			return nil, nil, nil, Deny("invalid marker destination")
		}
		major := actor.ID == office.LeaderID
		if !major && actor.ID != office.MinorID {
			return nil, nil, nil, Deny("faction officer required")
		}
		previous, other, last := office.MinorPlace, office.MajorPlace, office.MinorMarkMS
		if major {
			previous, other, last = office.MajorPlace, office.MinorPlace, office.MajorMarkMS
		}
		if other == place {
			return nil, nil, nil, Deny("other officer already marked destination")
		}
		if previous != place {
			if last > 0 && e.joyLifeNowMS() < last+60000 {
				return nil, nil, nil, Deny("faction marker cooldown")
			}
			if major {
				office.MajorPlace, office.MajorMarkMS = place, e.joyLifeNowMS()
			} else {
				office.MinorPlace, office.MinorMarkMS = place, e.joyLifeNowMS()
			}
			dirty = true
		}
	} else if op != "getCampUserList" {
		return nil, nil, nil, Deny("unsupported faction operation")
	}
	users := []any{}
	var major, minor any
	accounts := []string{}
	for _, m := range members {
		r := roles[m.Account]
		state, er := e.joyLifePractice(r)
		if er != nil {
			return nil, nil, nil, er
		}
		v := e.joyMountUser(r, state)
		prop, power := e.joyLifeProperty(state)
		prop["stateId"], prop["ability"] = state.StateID, power
		v["property"] = prop
		users = append(users, v)
		if m.ID == leader.ID {
			major = v
		}
		if m.ID == office.MinorID {
			minor = v
		}
		accounts = append(accounts, m.Account)
	}
	office.View = map[string]any{"campId": own.Sect, "majorUser": major, "minorUser": minor, "appointTime": office.AppointMS, "majorPlaceId": office.MajorPlace, "minorPlaceId": office.MinorPlace, "majorMarkTime": office.MajorMarkMS, "minorMarkTime": office.MinorMarkMS}
	if err = writePrivate(world, joyGovernanceKey(server), book); err != nil {
		return nil, nil, nil, err
	}
	notify := []string{}
	if dirty {
		notify = accounts
	}
	if op == "getCampUserList" {
		return map[string]any{"user": users, "camp": office.View}, changed, notify, nil
	}
	return map[string]any{"camp": office.View}, changed, notify, nil
}

type JoyLifeGovernancePush struct {
	Engine       *Engine
	World        string
	Server, Camp int64
}

func (p *JoyLifeGovernancePush) SharedAccount() string { return p.World }
func (p *JoyLifeGovernancePush) Refresh(world *storage.Role) (int, any, error) {
	book, err := p.Engine.joyGovernance(world, p.Server)
	if err != nil {
		return 0, nil, err
	}
	office := book.Camps[p.Camp]
	if office == nil || office.View == nil {
		return 0, nil, nil
	}
	w, err := p.Engine.joyMountWorld(world, p.Server)
	if err != nil {
		return 0, nil, err
	}
	leader := w.Members[office.LeaderID]
	if leader == nil || leader.Sect != p.Camp || leader.Rank != 1 {
		return 0, nil, nil
	}
	if office.MinorID != 0 {
		minor := w.Members[office.MinorID]
		if minor == nil || minor.Sect != p.Camp {
			return 0, nil, nil
		}
	}
	return 214181, map[string]any{"activityId": int64(814), "camp": office.View}, nil
}
