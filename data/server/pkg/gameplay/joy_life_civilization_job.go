package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func joyCivilMountKey(server int64, ids ...int64) string {
	id := int64(816)
	if len(ids) > 0 && ids[0] == 817 {
		id = 817
	}
	return fmt.Sprintf("joy-life:civilization:%d:mounts:v1:%d", id, server)
}
func (e *Engine) joyCivilMountWorld(world *storage.Role, server int64, ids ...int64) (*JoyLifeMountWorld, error) {
	p, err := readPrivate[*JoyLifeMountWorld](world, joyCivilMountKey(server, ids...))
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if p == nil || p.Period != start {
		p = &JoyLifeMountWorld{Period: start, Members: map[int64]*JoyLifeMountMember{}}
	}
	if p.Members == nil {
		p.Members = map[int64]*JoyLifeMountMember{}
	}
	return p, nil
}
func (e *Engine) JoyLifeCivilMountAccounts(world *storage.Role, server int64, ids ...int64) ([]string, error) {
	w, err := e.joyCivilMountWorld(world, server, ids...)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, m := range w.Members {
		out = append(out, m.Account)
	}
	sort.Strings(out)
	return out, nil
}
func (e *Engine) joyCivilMountUser(r *storage.Role, p *JoyLifeCivilization) map[string]any {
	name, _ := r.Attributes["7001"].(string)
	return map[string]any{"userId": r.ID, "name": name, "serverId": Get(r, 1061), "imageId": Get(r, 4003), "figure": Get(r, 3003), "stateId": p.StateID, "practiceSpeed": e.joyCivilSpeed(p), "sectId": p.SectID, "mountId": p.MountID, "roomId": p.RoomID}
}
func (e *Engine) JoyLifeCivilMountCommand(world, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []string, error) {
	activityID := args.N("activityId")
	base := int64(101)
	if activityID == 817 {
		base = 301
	}
	if (activityID != 816 && activityID != 817) || Get(actor, Key(2004, 5150)) == 0 || Get(actor, 1061) <= 0 {
		return nil, nil, Deny("joy life mounts locked")
	}
	selected, err := readPrivate[int64](actor, "joy-life:civilization:selected")
	if err != nil {
		return nil, nil, err
	}
	if selected != activityID || Get(actor, 16180) != activityID {
		return nil, nil, Deny("civilization not current")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, nil, Deny("joy life mounts outside period")
	}
	p, err := e.joyCivilState(actor, activityID, false)
	if err != nil {
		return nil, nil, err
	}
	if p == nil || p.Period != start {
		return nil, nil, Deny("enter joy life first")
	}
	if p.SectID == 0 {
		p.SectID = actor.ID%4 + base
		if err = writePrivate(actor, joyCivilKey(activityID), p); err != nil {
			return nil, nil, err
		}
	}
	server := Get(actor, 1061)
	w, err := e.joyCivilMountWorld(world, server, activityID)
	if err != nil {
		return nil, nil, err
	}
	previous := map[int64][3]int64{}
	for id, m := range w.Members {
		previous[id] = [3]int64{m.Mount, m.Room, m.Rank}
		r := roles[m.Account]
		if r == nil || r.ID != id || Get(r, 1061) != server {
			return nil, nil, Deny("joy life mount participants unavailable")
		}
	}
	joined := false
	if op == "enterSectMount" && w.Members[actor.ID] == nil {
		if len(w.Members) >= 256 {
			return nil, nil, Deny("joy life mount population full")
		}
		w.Members[actor.ID] = &JoyLifeMountMember{ID: actor.ID, Account: actor.Account, Sect: p.SectID}
		joined = true
	}
	states := map[int64]*JoyLifeCivilization{}
	powers := map[int64]int64{}
	changed := []string{}
	for id, m := range w.Members {
		r := roles[m.Account]
		v, er := readPrivate[*JoyLifeCivilization](r, joyCivilKey(activityID))
		if er != nil {
			return nil, nil, er
		}
		if v == nil || v.Period != start || v.Kind != JoyLifeCivilizationKind(activityID) {
			return nil, nil, Deny("civilization member state unavailable")
		}
		if v.SectID != m.Sect {
			return nil, nil, Deny("invalid mount membership")
		}
		if Get(r, Key(2004, 5150)) == 0 {
			if er = e.joyCivilSettle(v); er != nil {
				return nil, nil, er
			}
			v.MountID, v.RoomID = 0, 0
			if er = writePrivate(r, joyCivilKey(activityID), v); er != nil {
				return nil, nil, er
			}
			delete(w.Members, id)
			changed = append(changed, m.Account)
			joined = true
			continue
		}
		states[id] = v
		_, powers[id] = e.joyCivilProperty(v)
	}
	if joined || e.Sec() >= w.NextAllot {
		for sect := base; sect <= base+3; sect++ {
			list := []*JoyLifeMountMember{}
			for _, m := range w.Members {
				if m.Sect == sect {
					list = append(list, m)
				}
			}
			sort.Slice(list, func(i, j int) bool {
				if powers[list[i].ID] != powers[list[j].ID] {
					return powers[list[i].ID] > powers[list[j].ID]
				}
				return list[i].ID < list[j].ID
			})
			for index, m := range list {
				rank := int64(index + 1)
				job, room := int64(4), int64(1)
				switch {
				case rank == 1:
					job = 1
				case rank <= 3:
					job = 2
					room = rank - 1
				case rank <= 6:
					job = 3
					room = rank - 3
				default:
					room = (rank-7)/20 + 1
				}
				mount := base - 1 + (sect-base)*4 + job
				if e.joyCivilRow("JoylifePeak", p.Kind, mount) == nil {
					return nil, nil, Deny("mount job configuration missing")
				}
				v := states[m.ID]
				if v.MountID != mount || v.RoomID != room {
					if er := e.joyCivilSettle(v); er != nil {
						return nil, nil, er
					}
					v.MountID, v.RoomID = mount, room
					if er := writePrivate(roles[m.Account], joyCivilKey(activityID), v); er != nil {
						return nil, nil, er
					}
					changed = append(changed, m.Account)
				}
				m.Mount, m.Room, m.Rank = mount, room, rank
			}
		}
		w.NextAllot = (e.Sec()/60 + 1) * 60
	}
	own := w.Members[actor.ID]
	camp := p.SectID
	if op == "getMajorUser" || op == "getMountInfo" {
		camp = args.N("campId")
		if camp < base || camp > base+3 {
			return nil, nil, Deny("invalid faction")
		}
	}
	roomUsers := func(mount, room int64) []any {
		list := []*JoyLifeMountMember{}
		for _, m := range w.Members {
			if m.Mount == mount && m.Room == room {
				list = append(list, m)
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Rank < list[j].Rank })
		out := []any{}
		for _, m := range list {
			out = append(out, e.joyCivilMountUser(roles[m.Account], states[m.ID]))
		}
		return out
	}
	campCount := int64(0)
	var major *JoyLifeMountMember
	for _, m := range w.Members {
		if m.Sect == camp {
			campCount++
			if m.Rank == 1 {
				major = m
			}
		}
	}
	var out any
	switch op {
	case "enterSectMount":
		own.Viewing = true
		own.ViewMount, own.ViewRoom = own.Mount, own.Room
		row := map[string]any{"oldMountInfo": joyMountInfo(own), "nextAllotTime": w.NextAllot, "userInfoList": roomUsers(own.Mount, own.Room), "campUser": campCount}
		if old := previous[actor.ID]; old[0] > 0 && (old[0] != own.Mount || old[1] != own.Room) {
			row["oldMountInfo"] = map[string]any{"mountId": old[0], "roomId": old[1], "sectRank": old[2]}
			row["newMountInfo"] = joyMountInfo(own)
		}
		out = row
	case "enterOtherSectMount":
		mount, room := args.N("mountId"), args.N("roomId")
		if own == nil || mount < base || mount > base+15 || (mount-base)/4+base != p.SectID || room < 1 {
			return nil, nil, Deny("invalid mount visit")
		}
		users := roomUsers(mount, room)
		if len(users) == 0 {
			return nil, nil, Deny("mount room does not exist")
		}
		own.Viewing = true
		own.ViewMount, own.ViewRoom = mount, room
		out = map[string]any{"allUserInfoList": users, "campUser": campCount}
	case "leaveSectMount":
		if own == nil || !own.Viewing || args.N("mountId") != own.Mount || args.N("roomId") != own.Room {
			return nil, nil, Deny("mount visit not active")
		}
		own.Viewing = false
		own.ViewMount, own.ViewRoom = 0, 0
		out = map[string]any{"left": true}
	case "getMajorUser":
		row := map[string]any{"majorUser": nil, "myRank": int64(0)}
		if own != nil && own.Sect == camp {
			row["myRank"] = own.Rank
		}
		if major != nil {
			v := states[major.ID]
			r := roles[major.Account]
			info := e.joyCivilMountUser(r, v)
			prop, power := e.joyCivilProperty(v)
			prop["stateId"] = v.StateID
			info["property"] = prop
			info["powerVal"] = power
			row["majorUser"] = info
		}
		out = row
	case "getMountInfo":
		mounts := []any{}
		for job := int64(1); job <= 4; job++ {
			mount := base - 1 + (camp-base)*4 + job
			bounds := map[int64][2]int64{}
			for _, m := range w.Members {
				if m.Mount == mount {
					b := bounds[m.Room]
					if b[0] == 0 || m.Rank < b[0] {
						b[0] = m.Rank
					}
					b[1] = max(b[1], m.Rank)
					bounds[m.Room] = b
				}
			}
			ids := []int64{}
			for room := range bounds {
				ids = append(ids, room)
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			rooms := []any{}
			for _, room := range ids {
				b := bounds[room]
				rooms = append(rooms, map[string]any{"roomId": room, "startRank": b[0], "endRank": b[1]})
			}
			mounts = append(mounts, map[string]any{"mountId": mount, "roomList": rooms})
		}
		out = map[string]any{"mountInfoList": mounts, "nextAllotTime": w.NextAllot}
	default:
		return nil, nil, Deny("unsupported mount operation")
	}
	return out, changed, writePrivate(world, joyCivilMountKey(server, activityID), w)
}

type JoyLifeCivilMountPush struct {
	Engine         *Engine
	World          string
	Server, Player int64
	ActivityID     int64
}

func (p *JoyLifeCivilMountPush) SharedAccount() string { return p.World }
func (p *JoyLifeCivilMountPush) Refresh(world *storage.Role) (int, any, error) {
	w, err := p.Engine.joyCivilMountWorld(world, p.Server, p.ActivityID)
	if err != nil {
		return 0, nil, err
	}
	m := w.Members[p.Player]
	if m == nil {
		return 0, nil, nil
	}
	id := int64(816)
	if p.ActivityID == 817 {
		id = 817
	}
	return 214193, map[string]any{"activityId": id, "newMountInfo": joyMountInfo(m), "nextAllotTime": w.NextAllot}, nil
}
