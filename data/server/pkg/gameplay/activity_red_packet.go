package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const activityPacketKey = "activity-red-packet:v1"

type activityPacketClaim struct {
	Player  map[string]any `json:"player"`
	Rewards string         `json:"rewards"`
	Time    int64          `json:"time"`
}
type activityPacket struct {
	ID             string                `json:"id"`
	Content        string                `json:"content"`
	Param          []int64               `json:"param"`
	Sender         map[string]any        `json:"sender"`
	ExpiredTime    int64                 `json:"expiredTime"`
	Total          int                   `json:"total"`
	Received       []activityPacketClaim `json:"received"`
	LuckyPlayer    int64                 `json:"luckyPlayer"`
	Server, Period int64
}
type activityPacketBook struct{ Packets map[string]*activityPacket }
type activityPacketDaily struct{ Day, Count int64 }

func activityPacketPlayer(r *storage.Role) map[string]any {
	name, _ := r.Attributes["7001"].(string)
	return map[string]any{"roleId": r.ID, "name": name, "icon": Get(r, 4003), "border": Get(r, 5003)}
}
func (e *Engine) activityPackets(world *storage.Role) (*activityPacketBook, error) {
	b, er := readPrivate[*activityPacketBook](world, activityPacketKey)
	if er != nil {
		return nil, er
	}
	if b == nil {
		b = &activityPacketBook{}
	}
	if b.Packets == nil {
		b.Packets = map[string]*activityPacket{}
	}
	for id, c := range b.Packets {
		if e.Sec()*1000 >= c.ExpiredTime+86400000 {
			delete(b.Packets, id)
		}
	}
	return b, nil
}
func (e *Engine) PublishCastSwordPackets(world, actor, room *storage.Role, noticeRooms ...*storage.Role) error {
	st, er := e.swordState(actor)
	if er != nil {
		return er
	}
	if st.FullMerges <= st.PublishedMerges {
		return nil
	}
	scope, er := e.ChatScope(actor, "3-839")
	if er != nil {
		return er
	}
	if room == nil || room.Account != scope {
		return Deny("activity packet room mismatch")
	}
	var notice *storage.Role
	if len(noticeRooms) > 0 {
		notice = noticeRooms[0]
		noticeScope, err := e.ChatScope(actor, "1005-839")
		if err != nil {
			return err
		}
		if notice == nil || notice.Account != noticeScope {
			return Deny("activity packet notice room mismatch")
		}
	}
	b, er := e.activityPackets(world)
	if er != nil {
		return er
	}
	if st.FullMerges-st.PublishedMerges > 16 {
		return Deny("unexpected merge packet count")
	}
	h, er := readPrivate[*ChatHistory](room, "chat")
	if er != nil {
		return er
	}
	if h == nil {
		h = &ChatHistory{}
	}
	for n := st.PublishedMerges + 1; n <= st.FullMerges; n++ {
		if len(b.Packets) >= 10000 {
			return Deny("active activity packet capacity")
		}
		id := fmt.Sprintf("839:%d:%d:%d", st.Period, actor.ID, n)
		if b.Packets[id] != nil {
			return Deny("duplicate merge packet")
		}
		b.Packets[id] = &activityPacket{ID: id, Content: "3", Param: []int64{11, n}, Sender: activityPacketPlayer(actor), ExpiredTime: (e.Sec() + 3600) * 1000, Total: 10, Received: []activityPacketClaim{}, Server: Get(actor, 1061), Period: st.Period}
		h.Sequence++
		h.Messages = append(h.Messages, ChatMessage{ID: h.Sequence, RoomID: "3-839", SenderID: actor.ID, SendTime: e.Sec() * 1000, Content: "3", ContentType: 21, ExtraParams: id})
		if notice != nil {
			if er = e.appendActivityNotice(notice, actor, "1005-839", 21, "3", id); er != nil {
				return er
			}
		}
	}
	if len(h.Messages) > 100 {
		h.Messages = h.Messages[len(h.Messages)-100:]
	}
	st.PublishedMerges = st.FullMerges
	if er = writePrivate(actor, "cast-sword:v1", st); er != nil {
		return er
	}
	if er = writePrivate(room, "chat", h); er != nil {
		return er
	}
	return writePrivate(world, activityPacketKey, b)
}
func (e *Engine) activityPacketDaily(actor *storage.Role) (*activityPacketDaily, error) {
	p, er := readPrivate[*activityPacketDaily](actor, activityPacketKey)
	if er != nil {
		return nil, er
	}
	if p == nil {
		p = &activityPacketDaily{}
	}
	day := (e.Sec() + 28800) / 86400
	if p.Day != day {
		p.Day = day
		p.Count = 0
	}
	return p, nil
}
func (e *Engine) ActivityRedPacketState(world, actor *storage.Role) (any, error) {
	b, er := e.activityPackets(world)
	if er != nil {
		return nil, er
	}
	p, er := e.activityPacketDaily(actor)
	if er != nil {
		return nil, er
	}
	start, _, _ := e.activityPeriod()
	ids := []string{}
	for id, c := range b.Packets {
		if c.Server == Get(actor, 1061) && c.Period == start {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	rows := []any{}
	for _, id := range ids {
		c := b.Packets[id]
		state := 0
		if len(c.Received) >= c.Total {
			state = 2
		}
		if e.Sec()*1000 >= c.ExpiredTime {
			state = 3
		}
		for _, v := range c.Received {
			if gameconfig.Number(v.Player["roleId"]) == actor.ID {
				state = 1
			}
		}
		rows = append(rows, map[string]any{"id": id, "state": state, "content": c.Content, "expiredTime": c.ExpiredTime, "playerId": c.Sender["roleId"], "name": c.Sender["name"]})
	}
	return map[string]any{"activityId": 839, "stateList": rows, "num": p.Count, "limit": 10}, nil
}
func (e *Engine) ActivityRedPacket(world, actor *storage.Role, id int64, packet string, draw bool) (any, error) {
	if id != 839 {
		return nil, Deny("unknown packet activity")
	}
	if _, er := e.genericDefinition(actor, id); er != nil {
		return nil, er
	}
	b, er := e.activityPackets(world)
	if er != nil {
		return nil, er
	}
	c := b.Packets[packet]
	start, _, _ := e.activityPeriod()
	if c == nil || c.Server != Get(actor, 1061) || c.Period != start {
		return nil, Deny("activity packet unavailable")
	}
	p, er := e.activityPacketDaily(actor)
	if er != nil {
		return nil, er
	}
	ret := int64(0)
	claimed := false
	for _, v := range c.Received {
		if gameconfig.Number(v.Player["roleId"]) == actor.ID {
			claimed = true
		}
	}
	if claimed {
		ret = 146
	} else if e.Sec()*1000 >= c.ExpiredTime || !e.activityOpen() {
		ret = 145
	} else if len(c.Received) >= c.Total {
		ret = 147
	} else if p.Count >= 10 {
		ret = 148
	}
	rewards := ""
	if draw && ret == 0 {
		a := NewAward()
		if er = e.Grant(actor, a, 101000, 5); er != nil {
			return nil, er
		}
		rewards = "101000=5"
		c.Received = append(c.Received, activityPacketClaim{Player: activityPacketPlayer(actor), Rewards: rewards, Time: e.Sec() * 1000})
		p.Count++
		if c.LuckyPlayer == 0 {
			c.LuckyPlayer = actor.ID
		}
		if er = writePrivate(actor, activityPacketKey, p); er != nil {
			return nil, er
		}
		if er = writePrivate(world, activityPacketKey, b); er != nil {
			return nil, er
		}
	}
	return map[string]any{"ret": ret, "data": c, "rewards": rewards}, nil
}
