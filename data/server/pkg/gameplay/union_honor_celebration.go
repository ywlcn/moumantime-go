package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type HonorReceive struct {
	PlayerID  int64  `json:"playerId" msgpack:"playerId"`
	Member    bool   `json:"member" msgpack:"member"`
	Time      int64  `json:"time" msgpack:"time"`
	Lucky     int64  `json:"lucky" msgpack:"lucky"`
	AwardData *Award `json:"awardData" msgpack:"awardData"`
}
type HonorPacket struct {
	ID            int64          `json:"id" msgpack:"id"`
	UnionID       int64          `json:"unionId" msgpack:"unionId"`
	Tid           int64          `json:"tid" msgpack:"tid"`
	PlayerID      int64          `json:"playerId" msgpack:"playerId"`
	Index         int64          `json:"index" msgpack:"index"`
	ReceiveRecord []HonorReceive `json:"receiveRecord" msgpack:"receiveRecord"`
}
type HonorGreeting struct {
	PlayerID      int64 `json:"playerId" msgpack:"playerId"`
	GreetingIndex int64 `json:"greetingIndex" msgpack:"greetingIndex"`
}
type HonorCelebration struct {
	UnionID, TrophyRoadTid, BeginTime, EndTime int64
	Members                                    map[int64]UnionMember
	Packets                                    []*HonorPacket
	Buy                                        map[int64]map[int64]int64
	Got                                        map[int64]map[int64]int64
	Congrats                                   map[int64]int64
	Greetings                                  []HonorGreeting
	Guests                                     map[int64]string
}

func (e *Engine) honorOpenCelebration(h *HonorLedger, g *HonorStanding, u *UnionData) {
	if old := h.Celebrations[u.ID]; old != nil && old.EndTime > e.Sec()*1000 {
		return
	}
	for _, road := range e.Config.Tables["TrophyRoad"] {
		key := fmt.Sprintf("%d:%d", u.ID, road.N("tid"))
		if road.N("type") != 3 || road.N("score") > e.honorStandingScore(g, true) || h.Opened[key] {
			continue
		}
		members := map[int64]UnionMember{}
		for id, m := range u.Members {
			// The client has one lockUnionId. A transfer cannot acquire a second
			// simultaneous member slot; the first active celebration owns it.
			lockedElsewhere := false
			for _, existing := range h.Celebrations {
				if existing.UnionID == u.ID || existing.EndTime <= e.Sec()*1000 {
					continue
				}
				if old, ok := existing.Members[id]; ok && old.Account == m.Account {
					lockedElsewhere = true
					break
				}
			}
			if lockedElsewhere {
				continue
			}
			members[id] = m
		}
		h.Celebrations[u.ID] = &HonorCelebration{UnionID: u.ID, TrophyRoadTid: road.N("tid"), BeginTime: e.Sec() * 1000, EndTime: (e.Sec() + 86400) * 1000, Members: members, Packets: []*HonorPacket{}, Buy: map[int64]map[int64]int64{}, Got: map[int64]map[int64]int64{}, Congrats: map[int64]int64{}, Greetings: []HonorGreeting{}}
		h.Opened[key] = true
		break
	}
}
func honorCounts(m map[int64]map[int64]int64, id int64) map[int64]int64 {
	v := m[id]
	if v == nil {
		v = map[int64]int64{}
		m[id] = v
	}
	return v
}
func honorIsMember(c *HonorCelebration, r *storage.Role) bool {
	m, ok := c.Members[r.ID]
	return ok && m.Account == r.Account
}
func (e *Engine) honorCanReceive(c *HonorCelebration, p *HonorPacket, r *storage.Role) bool {
	if e.Sec()*1000 >= c.EndTime || e.Sec()*1000 < c.BeginTime {
		return false
	}
	member := honorIsMember(c, r)
	idx := 0
	if !member {
		idx = 1
	}
	row := e.Config.Get("RedEnvelope", p.Tid)
	personal, packet := row.A("personLimit"), row.A("redPacketLimt")
	if len(personal) != 2 || len(packet) != 2 {
		return false
	}
	if honorCounts(c.Got, r.ID)[p.Tid] >= gameconfig.Number(personal[idx]) {
		return false
	}
	used := int64(0)
	for _, rev := range p.ReceiveRecord {
		if rev.PlayerID == r.ID {
			return false
		}
		if rev.Member == member {
			used++
		}
	}
	return used < gameconfig.Number(packet[idx])
}
func (e *Engine) UnionHonorCelebrationPush(shared, actor *storage.Role) (any, error) {
	h, err := e.honorLedger(shared)
	if err != nil {
		return nil, err
	}
	list := []any{}
	lock := int64(0)
	ids := []int64{}
	for id := range h.Celebrations {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		c := h.Celebrations[id]
		if c.EndTime+86400000 < e.Sec()*1000 {
			continue
		}
		dot := false
		for _, p := range c.Packets {
			if e.honorCanReceive(c, p, actor) {
				dot = true
				break
			}
		}
		member := honorIsMember(c, actor)
		if member && e.Sec()*1000 < c.EndTime {
			lock = c.UnionID
		}
		list = append(list, map[string]any{"unionId": c.UnionID, "trophyRoadTid": c.TrophyRoadTid, "beginTime": c.BeginTime, "endTime": c.EndTime, "beginShowTime": c.BeginTime - 1, "redEnvelopeDot": dot, "congratulateDot": !member && c.Congrats[actor.ID] < e.Config.Constants.N("UNION_CEREMONY_LIMIT"), "gotCount": honorCounts(c.Got, actor.ID)})
	}
	return map[string]any{"celebrationList": list, "lockUnionId": lock}, nil
}

type HonorNotice struct {
	Account string
	OpCode  int64
	Data    any
}
type UnionHonorPush struct {
	World             string
	UnionID, PacketID int64
}

func (e *Engine) RefreshUnionHonorPush(shared, actor *storage.Role, n *UnionHonorPush) (any, error) {
	if n.PacketID == 0 {
		return e.UnionHonorCelebrationPush(shared, actor)
	}
	h, err := e.honorLedger(shared)
	if err != nil {
		return nil, err
	}
	c := h.Celebrations[n.UnionID]
	if c == nil {
		return nil, nil
	}
	for _, p := range c.Packets {
		if p.ID == n.PacketID {
			return map[string]any{"unionId": p.UnionID, "redEnvelope": p}, nil
		}
	}
	return nil, nil
}

// Called after the business transaction commits. Reconnecting recipients also
// receive the durable celebration snapshot through the login hook.
func (e *Engine) UnionHonorNotices(shared *storage.Role, packet *HonorPacket) ([]HonorNotice, error) {
	h, err := e.honorLedger(shared)
	if err != nil {
		return nil, err
	}
	recipients := map[string]int64{}
	for _, c := range h.Celebrations {
		if c.EndTime+86400000 < e.Sec()*1000 {
			continue
		}
		if packet != nil && c.UnionID != packet.UnionID {
			continue
		}
		for id, m := range c.Members {
			recipients[m.Account] = id
		}
		for id, account := range c.Guests {
			recipients[account] = id
		}
	}
	out := []HonorNotice{}
	for account, id := range recipients {
		_ = id
		out = append(out, HonorNotice{account, 611251, &UnionHonorPush{World: shared.Account}})
		if packet != nil {
			out = append(out, HonorNotice{account, 611252, &UnionHonorPush{World: shared.Account, UnionID: packet.UnionID, PacketID: packet.ID}})
		}
	}
	return out, nil
}
func (e *Engine) honorCelebration(h *HonorLedger, u *UnionRegistry, r *storage.Role, op string, unionID, tid, id, index int64, filter map[int64][]int64) (any, error) {
	if op == "redEnvelopeFilter" {
		result := map[int64][]int64{}
		for guild, ids := range filter {
			result[guild] = []int64{}
			c := h.Celebrations[guild]
			if c == nil {
				continue
			}
			for _, id := range ids {
				for _, p := range c.Packets {
					if p.ID == id && e.honorCanReceive(c, p, r) {
						result[guild] = append(result[guild], id)
					}
				}
			}
		}
		return map[string]any{"unionRedEnvelope": result}, nil
	}
	if op == "redEnvelopeBuy" {
		g := u.ForRole(r.ID)
		if g == nil {
			return nil, Deny("not in union")
		}
		unionID = g.ID
	}
	c := h.Celebrations[unionID]
	if c == nil {
		return nil, Deny("no union celebration")
	}
	if c.Guests == nil {
		c.Guests = map[int64]string{}
	}
	c.Guests[r.ID] = r.Account
	if op == "celebrationSettlement" {
		if e.Sec()*1000 < c.EndTime {
			return nil, Deny("celebration still active")
		}
		if !honorIsMember(c, r) {
			return nil, Deny("not a celebration member")
		}
		return map[string]any{"congratulateNum": len(c.Congrats)}, nil
	}
	if e.Sec()*1000 < c.BeginTime || e.Sec()*1000 >= c.EndTime {
		return nil, Deny("celebration not active")
	}
	if op == "celebrationEnter" {
		dot := false
		for _, p := range c.Packets {
			if e.honorCanReceive(c, p, r) {
				dot = true
				break
			}
		}
		return map[string]any{"buyCount": honorCounts(c.Buy, r.ID), "gotCount": honorCounts(c.Got, r.ID), "redEnvelopeList": c.Packets, "congratulate": c.Congrats[r.ID], "greetingList": c.Greetings, "redEnvelopeDot": dot}, nil
	}
	if op == "congratulate" {
		if honorIsMember(c, r) || index < 0 || index >= 8 || c.Congrats[r.ID] >= e.Config.Constants.N("UNION_CEREMONY_LIMIT") {
			return nil, Deny("congratulation unavailable")
		}
		a := NewAward()
		ids, ns := e.Config.Constants.A("UNION_CEREMONY_CONGRATS_REWARD_ITEM"), e.Config.Constants.A("UNION_CEREMONY_CONGRATS_REWARD_NUM")
		if len(ids) == 0 || len(ids) != len(ns) {
			return nil, Deny("congratulation reward missing")
		}
		for i, item := range ids {
			if err := e.Grant(r, a, gameconfig.Number(item), gameconfig.Number(ns[i])); err != nil {
				return nil, err
			}
		}
		c.Congrats[r.ID]++
		c.Greetings = append(c.Greetings, HonorGreeting{r.ID, index})
		return map[string]any{"awardData": a}, nil
	}
	if op == "redEnvelopeCount" {
		counts := map[int64]int64{}
		for role, items := range c.Buy {
			if items[tid] > 0 {
				counts[role] = items[tid]
			}
		}
		return map[string]any{"countInfo": counts}, nil
	}
	if op == "redEnvelopeBuy" {
		row := e.Config.Get("RedEnvelope", tid)
		if row == nil || row.N("trophyRoadTid") != c.TrophyRoadTid || row.N("type") != 1 || !honorIsMember(c, r) {
			return nil, Deny("red envelope purchase unavailable")
		}
		bought := honorCounts(c.Buy, r.ID)
		n := bought[tid]
		prices := row.A("price")
		if n < 0 || n >= int64(len(prices)) {
			return nil, Deny("red envelope purchase limit")
		}
		cost := gameconfig.Number(prices[n])
		if cost < 0 {
			return nil, Deny("invalid packet price")
		}
		if err := Spend(r, 101000, cost); err != nil {
			return nil, err
		}
		if h.NextPacket >= 9007199254740991 {
			return nil, Deny("packet id overflow")
		}
		h.NextPacket++
		p := &HonorPacket{ID: h.NextPacket, UnionID: unionID, Tid: tid, PlayerID: r.ID, Index: n, ReceiveRecord: []HonorReceive{}}
		c.Packets = append(c.Packets, p)
		bought[tid]++
		return map[string]any{"buyCount": bought, "redEnvelope": p}, nil
	}
	if op == "redEnvelope" {
		packets := []*HonorPacket{}
		for i := len(c.Packets) - 1; i >= 0; i-- {
			p := c.Packets[i]
			if tid == 0 || p.Tid == tid {
				packets = append(packets, p)
			}
		}
		if index < 0 {
			return nil, Deny("invalid packet page")
		}
		total := len(packets)
		start := min(int(index), total)
		return map[string]any{"totalNum": total, "redEnvelopeList": packets[start:min(start+99, total)]}, nil
	}
	var packet *HonorPacket
	for _, p := range c.Packets {
		if p.ID == id {
			packet = p
			break
		}
	}
	if packet == nil {
		return nil, Deny("red envelope not found")
	}
	if op == "redEnvelopeGet" {
		return map[string]any{"redEnvelope": packet}, nil
	}
	if op != "redEnvelopeReceive" || !e.honorCanReceive(c, packet, r) {
		return nil, Deny("red envelope receive unavailable")
	}
	// Type-1 cfg reward is paid to each eligible recipient. Paid recharge type-2
	// packets require the recharge fulfillment producer, not a free buy route.
	text, _ := e.Config.Get("RedEnvelope", packet.Tid)["reward"].(string)
	if text == "" {
		return nil, Deny("packet reward not available")
	}
	a := NewAward()
	for _, pair := range strings.Split(text, "|") {
		parts := strings.Split(pair, "=")
		if len(parts) != 2 {
			return nil, Deny("invalid packet reward")
		}
		item, x := strconv.ParseInt(parts[0], 10, 64)
		n, y := strconv.ParseInt(parts[1], 10, 64)
		if x != nil || y != nil || n <= 0 {
			return nil, Deny("invalid packet reward")
		}
		if err := e.Grant(r, a, item, n); err != nil {
			return nil, err
		}
	}
	packet.ReceiveRecord = append(packet.ReceiveRecord, HonorReceive{PlayerID: r.ID, Member: honorIsMember(c, r), Time: e.Sec() * 1000, Lucky: 0, AwardData: a})
	got := honorCounts(c.Got, r.ID)
	got[packet.Tid]++
	return map[string]any{"gotCount": got, "redEnvelope": packet}, nil
}
