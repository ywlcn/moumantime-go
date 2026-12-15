package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Local v1 policy: one-level relationships, three followers per seated master.
const MajorFollowerCapacityV1 int64 = 3

type MajorRelation struct {
	Master, Slave, Timestamp    int64
	MasterAccount, SlaveAccount string
}
type MajorApplication struct {
	SlaveID   int64  `json:"slaveid" msgpack:"slaveid"`
	Timestamp int64  `json:"timestamp" msgpack:"timestamp"`
	Content   string `json:"content" msgpack:"content"`
	Account   string `json:"account" msgpack:"-"`
}
type MajorRelations struct {
	Version      int
	Links        map[int64]MajorRelation
	Applications map[int64]map[int64]MajorApplication
	OnlyUnion    map[int64]bool
}

func majorRelationState(b *MajorBoard) *MajorRelations {
	if b.Relations == nil {
		b.Relations = &MajorRelations{Version: 1}
	}
	r := b.Relations
	if r.Links == nil {
		r.Links = map[int64]MajorRelation{}
	}
	if r.Applications == nil {
		r.Applications = map[int64]map[int64]MajorApplication{}
	}
	if r.OnlyUnion == nil {
		r.OnlyUnion = map[int64]bool{}
	}
	return r
}
func majorChildren(r *MajorRelations, id int64) []MajorRelation {
	out := []MajorRelation{}
	for _, v := range r.Links {
		if v.Master == id {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slave < out[j].Slave })
	return out
}
func majorHasSeat(b *MajorBoard, id int64) bool {
	for _, v := range b.Seats {
		if v.Occupier == id {
			return true
		}
	}
	return false
}
func majorRelationsProject(b *MajorBoard, id int64, p map[string]any) map[string]any {
	r := majorRelationState(b)
	slaves := []any{}
	for _, v := range majorChildren(r, id) {
		slaves = append(slaves, map[string]any{"slaveId": v.Slave, "timestamp": v.Timestamp})
	}
	apps := []any{}
	keys := []int64{}
	for key := range r.Applications[id] {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, key := range keys {
		v := r.Applications[id][key]
		apps = append(apps, map[string]any{"slaveid": v.SlaveID, "timestamp": v.Timestamp, "content": v.Content})
	}
	p["slaves"] = slaves
	p["applyBeSlave"] = apps
	p["onlyUnion"] = r.OnlyUnion[id]
	p["maxSlaves"] = MajorFollowerCapacityV1
	return p
}
func MajorRelationProjection(world, actor *storage.Role) (map[string]any, error) {
	w, err := ReadMajorWorld(world)
	if err != nil {
		return nil, err
	}
	b := w.Servers[Get(actor, 1061)]
	if b == nil {
		return nil, Deny("major board unavailable")
	}
	p, err := majorPlayer(actor)
	if err != nil {
		return nil, err
	}
	return majorRelationsProject(b, actor.ID, p), nil
}
func majorRelationIDs(b *MajorBoard, actor, other int64, add func(int64)) {
	if b.Relations == nil {
		return
	}
	r := b.Relations
	for _, id := range []int64{actor, other} {
		if id <= 0 {
			continue
		}
		if v, ok := r.Links[id]; ok {
			add(v.Master)
		}
		for _, v := range r.Links {
			if v.Master == id {
				add(v.Slave)
			}
		}
		for id := range r.Applications[id] {
			add(id)
		}
	}
}
func majorSameUnion(u *UnionRegistry, a, b *storage.Role) bool {
	ga, gb := u.ForRole(a.ID), u.ForRole(b.ID)
	if ga == nil || gb == nil || ga.ID != gb.ID || Get(a, 1052) != ga.ID || Get(b, 1052) != gb.ID {
		return false
	}
	ma, mb := ga.Members[a.ID], gb.Members[b.ID]
	return ma.ID == a.ID && mb.ID == b.ID && ma.Account == a.Account && mb.Account == b.Account
}
func majorRelationText(s string) bool {
	if s == " " {
		return true
	}
	if len(utf16.Encode([]rune(s))) < 1 || len(utf16.Encode([]rune(s))) > 40 || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || strings.ContainsRune("<>[]", r) {
			return false
		}
	}
	return true
}

func (e *Engine) MajorPowersRelation(world, unions, actor *storage.Role, roles map[int64]*storage.Role, op string, other int64, agree bool, content string) (any, error) {
	server := Get(actor, 1061)
	if actor.ID <= 0 || actor.Account == "" || roles[actor.ID] != actor || server <= 0 || Get(actor, Key(2004, 5888)) == 0 {
		return nil, Deny("major relations locked")
	}
	w, err := ReadMajorWorld(world)
	if err != nil {
		return nil, err
	}
	b := w.Servers[server]
	if b == nil || b.Version != 1 {
		return nil, Deny("load major board first")
	}
	state := majorRelationState(b)
	if state.Version != 1 {
		return nil, Deny("unsupported major relation version")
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
	touched := map[int64]bool{actor.ID: true}
	target := func(id int64) (*storage.Role, error) {
		r := roles[id]
		if r == nil || r.ID != id || r.Account == "" || Get(r, 1061) != server || Get(r, Key(2004, 5888)) == 0 {
			return nil, Deny("major relation player unavailable")
		}
		return r, nil
	}
	eligible := func(slave, master *storage.Role) error {
		if slave.ID == master.ID || state.Links[slave.ID].Master != 0 || len(majorChildren(state, slave.ID)) != 0 || majorHasSeat(b, slave.ID) || state.Links[master.ID].Master != 0 || !majorHasSeat(b, master.ID) {
			return Deny("invalid major relation hierarchy")
		}
		sp, er := majorPlayer(slave)
		if er != nil {
			return er
		}
		if gameconfig.Number(sp["leaveSlaveTs"])+e.Config.Constants.N("MAJOR_PLAYER_RELEASE_SLAVE_DURATION")*3600000 > e.Sec()*1000 {
			return Deny("major follow cooldown")
		}
		if len(majorChildren(state, master.ID)) >= int(MajorFollowerCapacityV1) {
			return Deny("major followers full")
		}
		if state.OnlyUnion[master.ID] {
			u, er := ReadUnions(unions)
			if er != nil {
				return er
			}
			if !majorSameUnion(u, slave, master) {
				return Deny("major follow requires current same union")
			}
		}
		return nil
	}
	switch op {
	case "applyBeSlave":
		if !majorRelationText(content) {
			return nil, Deny("invalid major application content")
		}
		master, er := target(other)
		if er != nil {
			return nil, er
		}
		if er = eligible(actor, master); er != nil {
			return nil, er
		}
		if state.Applications[other] == nil {
			state.Applications[other] = map[int64]MajorApplication{}
		}
		if _, ok := state.Applications[other][actor.ID]; !ok && len(state.Applications[other]) >= int(e.Config.Constants.N("MAJOR_APPLY_LIMIT_COUNT")) {
			return nil, Deny("major applications full")
		}
		if prev, ok := state.Applications[other][actor.ID]; !ok || prev.Content != content {
			state.Applications[other][actor.ID] = MajorApplication{SlaveID: actor.ID, Timestamp: e.Sec() * 1000, Content: content, Account: actor.Account}
		}
		touched[other] = true
	case "approvalBeSlave":
		if other == 0 {
			if agree {
				return nil, Deny("cannot accept all major applicants")
			}
			state.Applications[actor.ID] = map[int64]MajorApplication{}
		} else {
			app, ok := state.Applications[actor.ID][other]
			if !ok {
				return nil, Deny("major application missing")
			}
			if !agree {
				delete(state.Applications[actor.ID], other)
				break
			}
			slave, er := target(other)
			if er != nil {
				return nil, er
			}
			if app.Account != "" && app.Account != slave.Account {
				return nil, Deny("major applicant identity changed")
			}
			if er = eligible(slave, actor); er != nil {
				return nil, er
			}
			state.Links[slave.ID] = MajorRelation{Master: actor.ID, Slave: slave.ID, Timestamp: e.Sec() * 1000, MasterAccount: actor.Account, SlaveAccount: slave.Account}
			for _, apps := range state.Applications {
				delete(apps, slave.ID)
			}
			touched[slave.ID] = true
		}
	case "releaseSlave":
		if other == 0 {
			relation, ok := state.Links[actor.ID]
			if !ok || relation.SlaveAccount != actor.Account {
				return nil, Deny("major master missing")
			}
			master, er := target(relation.Master)
			if er != nil {
				return nil, er
			}
			if relation.MasterAccount != master.Account {
				return nil, Deny("major master ownership changed")
			}
			if er = Spend(actor, e.Config.Constants.N("MAJOR_BREAK_COST_ITEM"), e.Config.Constants.N("MAJOR_BREAK_COST_ITEM_COUNT")); er != nil {
				return nil, er
			}
			if first, _ := p["firstLeaveMaster"].(bool); first {
				p["firstLeaveMaster"] = false
			} else {
				p["leaveSlaveTs"] = e.Sec() * 1000
			}
			if err = writePrivate(actor, MajorPowersPlayerKey, p); err != nil {
				return nil, err
			}
			delete(state.Links, actor.ID)
			touched[master.ID] = true
		} else {
			relation, ok := state.Links[other]
			if !ok || relation.Master != actor.ID || relation.MasterAccount != actor.Account {
				return nil, Deny("not your major follower")
			}
			slave, er := target(other)
			if er != nil {
				return nil, er
			}
			if relation.SlaveAccount != slave.Account {
				return nil, Deny("major follower ownership changed")
			}
			delete(state.Links, other)
			touched[other] = true
		}
	case "onlySameUnion":
		state.OnlyUnion[actor.ID] = !state.OnlyUnion[actor.ID]
	default:
		return nil, Deny("unknown major relationship operation")
	}
	for id := range touched {
		r, er := target(id)
		if er != nil {
			return nil, er
		}
		rp, er := majorPlayer(r)
		if er != nil {
			return nil, er
		}
		rp = majorRelationsProject(b, id, rp)
		r.Set(2158, state.Links[id].Master)
		r.Set(8158, state.OnlyUnion[id])
		r.Set(9158, int64(len(majorChildren(state, id))))
		if er = writePrivate(r, MajorPowersPlayerKey, rp); er != nil {
			return nil, er
		}
	}
	// Seats cache the authoritative relationship count for persisted readers too.
	for i := range b.Seats {
		b.Seats[i].Slave = 0
		if b.Seats[i].Occupier != 0 {
			b.Seats[i].Slave = int64(len(majorChildren(state, b.Seats[i].Occupier)))
		}
	}
	if err = e.majorDailyRefresh(b, roles); err != nil {
		return nil, err
	}
	if err = writePrivate(world, MajorPowersWorldKey, w); err != nil {
		return nil, err
	}
	return map[string]any{"onlyUnion": state.OnlyUnion[actor.ID]}, nil
}
