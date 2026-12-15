package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type JoyLifeMountMember struct {
	ID, Sect, Mount, Room, Rank int64
	Account                     string
	Viewing                     bool
	ViewMount, ViewRoom         int64
}
type JoyLifeMountWorld struct {
	Period, NextAllot int64
	Members           map[int64]*JoyLifeMountMember
}

func joyMountKey(server int64) string { return fmt.Sprintf("joy-life:mounts:v1:%d", server) }
func (e *Engine) joyMountWorld(world *storage.Role, server int64) (*JoyLifeMountWorld, error) {
	p, err := readPrivate[*JoyLifeMountWorld](world, joyMountKey(server))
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
func (e *Engine) JoyLifeMountAccounts(world *storage.Role, server int64) ([]string, error) {
	w, err := e.joyMountWorld(world, server)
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
func (e *Engine) joyLifePracticeSpeed(p *JoyLifePractice) int64 {
	base := e.joyLifeStateRow(p.StateID).N("practiceSpeed")
	if p.MountID == 0 {
		return base
	}
	row := e.joyLifeConfig("JoylifePeak", "id", p.MountID)
	if row == nil {
		return base
	}
	return base + (base*row.N("attributeAdd")+999)/1000
}
func joyMountInfo(m *JoyLifeMountMember) map[string]any {
	return map[string]any{"mountId": m.Mount, "roomId": m.Room, "sectRank": m.Rank}
}
func (e *Engine) joyMountUser(r *storage.Role, p *JoyLifePractice) map[string]any {
	name, _ := r.Attributes["7001"].(string)
	return map[string]any{"userId": r.ID, "name": name, "serverId": Get(r, 1061), "imageId": Get(r, 4003), "figure": Get(r, 3003), "stateId": p.StateID, "practiceSpeed": e.joyLifePracticeSpeed(p), "sectId": p.SectID, "mountId": p.MountID, "roomId": p.RoomID}
}
func (e *Engine) JoyLifeMountCommand(world, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []string, error) {
	if args.N("activityId") != 814 || Get(actor, Key(2004, 5150)) == 0 || Get(actor, 1061) <= 0 {
		return nil, nil, Deny("joy life mounts locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, nil, Deny("joy life mounts outside period")
	}
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return nil, nil, err
	}
	if p == nil || p.Period != start {
		return nil, nil, Deny("enter joy life first")
	}
	if p.SectID == 0 {
		p.SectID = actor.ID%4 + 1
	}
	server := Get(actor, 1061)
	w, err := e.joyMountWorld(world, server)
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
	states := map[int64]*JoyLifePractice{}
	powers := map[int64]int64{}
	changed := []string{}
	for id, m := range w.Members {
		r := roles[m.Account]
		v, er := e.joyLifePractice(r)
		if er != nil {
			return nil, nil, er
		}
		if v.SectID != m.Sect {
			return nil, nil, Deny("invalid mount membership")
		}
		if Get(r, Key(2004, 5150)) == 0 {
			if er = e.joyLifeSettle(v); er != nil {
				return nil, nil, er
			}
			v.MountID, v.RoomID = 0, 0
			if er = writePrivate(r, joyLifeStateKey, v); er != nil {
				return nil, nil, er
			}
			delete(w.Members, id)
			changed = append(changed, m.Account)
			joined = true
			continue
		}
		states[id] = v
		_, powers[id] = e.joyLifeProperty(v)
	}
	if joined || e.Sec() >= w.NextAllot {
		for sect := int64(1); sect <= 4; sect++ {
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
				mount := (sect-1)*4 + job
				if e.joyLifeConfig("JoylifePeak", "id", mount) == nil {
					return nil, nil, Deny("mount job configuration missing")
				}
				v := states[m.ID]
				if v.MountID != mount || v.RoomID != room {
					if er := e.joyLifeSettle(v); er != nil {
						return nil, nil, er
					}
					v.MountID, v.RoomID = mount, room
					if er := writePrivate(roles[m.Account], joyLifeStateKey, v); er != nil {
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
		if camp < 1 || camp > 4 {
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
			out = append(out, e.joyMountUser(roles[m.Account], states[m.ID]))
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
		if own == nil || mount < 1 || mount > 16 || (mount-1)/4+1 != p.SectID || room < 1 {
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
			info := e.joyMountUser(r, v)
			prop, power := e.joyLifeProperty(v)
			prop["stateId"] = v.StateID
			info["property"] = prop
			info["powerVal"] = power
			row["majorUser"] = info
		}
		out = row
	case "getMountInfo":
		mounts := []any{}
		for job := int64(1); job <= 4; job++ {
			mount := (camp-1)*4 + job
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
	return out, changed, writePrivate(world, joyMountKey(server), w)
}

type JoyLifeMountPush struct {
	Engine         *Engine
	World          string
	Server, Player int64
}

func (p *JoyLifeMountPush) SharedAccount() string { return p.World }
func (p *JoyLifeMountPush) Refresh(world *storage.Role) (int, any, error) {
	w, err := p.Engine.joyMountWorld(world, p.Server)
	if err != nil {
		return 0, nil, err
	}
	m := w.Members[p.Player]
	if m == nil {
		return 0, nil, nil
	}
	return 214193, map[string]any{"activityId": int64(814), "newMountInfo": joyMountInfo(m), "nextAllotTime": w.NextAllot}, nil
}
