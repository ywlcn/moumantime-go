package gameplay

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

const systemPacketKey = "system-red-packet:v1"

type SystemPacketPending struct {
	PacketID         string `json:"packetId" msgpack:"packetId"`
	ConfigID         int64  `json:"configId" msgpack:"configId"`
	Param            string `json:"param" msgpack:"param"`
	ShareExpiredTime int64  `json:"shareExpiredTime" msgpack:"shareExpiredTime"`
}
type systemPacketPlayer struct {
	Day     int64
	Counts  map[int64]int64
	Pending map[string]SystemPacketPending
}
type systemPacketClaim struct {
	PlayerID  int64  `json:"playerId" msgpack:"playerId"`
	AwardData *Award `json:"awardData" msgpack:"awardData"`
	Time      int64  `json:"time" msgpack:"time"`
}
type systemPacketRecord struct {
	PacketID       string              `json:"packetId"`
	ConfigID       int64               `json:"configId"`
	Param          string              `json:"param"`
	SenderID       int64               `json:"senderId"`
	ExpiredTime    int64               `json:"expiredTime"`
	Total          int                 `json:"total"`
	Received       []systemPacketClaim `json:"received"`
	Scope          string              `json:"-"`
	Channel, Union int64
	Slots          []systemPacketSlot
}
type systemPacketSlot struct{ Item, Count int64 }
type systemPacketWorld struct {
	Packets map[string]*systemPacketStored
}

// The storage wrapper retains scope and slots while public responses expose only original wire fields.
type systemPacketStored struct {
	Detail systemPacketRecord
	Scope  string
}

func (e *Engine) systemPacketPlayer(r *storage.Role) (*systemPacketPlayer, error) {
	p, er := readPrivate[*systemPacketPlayer](r, systemPacketKey)
	if er != nil {
		return nil, er
	}
	if p == nil {
		p = &systemPacketPlayer{}
	}
	day := (e.Sec() + 28800) / 86400
	if p.Day != day {
		p.Day = day
		p.Counts = map[int64]int64{}
	}
	if p.Counts == nil {
		p.Counts = map[int64]int64{}
	}
	if p.Pending == nil {
		p.Pending = map[string]SystemPacketPending{}
	}
	for id, v := range p.Pending {
		if v.ShareExpiredTime <= e.Sec()*1000 {
			delete(p.Pending, id)
		}
	}
	return p, nil
}
func (e *Engine) SystemRedPacketDaily(r *storage.Role) error {
	p, er := e.systemPacketPlayer(r)
	if er != nil {
		return er
	}
	for _, row := range e.Config.Tables["SystemRedPacket"] {
		r.Set(Key(62001, row.N("tid")), p.Counts[row.N("tid")])
	}
	return writePrivate(r, systemPacketKey, p)
}
func (e *Engine) SystemRedPacketPending(r *storage.Role) ([]SystemPacketPending, error) {
	p, er := e.systemPacketPlayer(r)
	if er != nil {
		return nil, er
	}
	out := []SystemPacketPending{}
	for _, v := range p.Pending {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PacketID < out[j].PacketID })
	return out, nil
}
func (e *Engine) SystemRedPacketProduce(r *storage.Role, config, item, count int64) error {
	if config == 0 {
		return nil
	}
	if e.Config.Get("SystemRedPacket", config) == nil {
		return Deny("unknown system packet configuration")
	}
	p, er := e.systemPacketPlayer(r)
	if er != nil {
		return er
	}
	if len(p.Pending) >= 256 {
		return Deny("too many pending red packets")
	}
	var token [16]byte
	if _, er = rand.Read(token[:]); er != nil {
		return er
	}
	id := fmt.Sprintf("%d-%s", r.ID, hex.EncodeToString(token[:]))
	p.Pending[id] = SystemPacketPending{PacketID: id, ConfigID: config, Param: fmt.Sprintf("%d=%d", item, count), ShareExpiredTime: (e.Sec() + 600) * 1000}
	return writePrivate(r, systemPacketKey, p)
}
func (e *Engine) systemPacketSlots(config int64) ([]systemPacketSlot, error) {
	row := e.Config.Get("SystemRedPacket", config)
	if row == nil {
		return nil, Deny("unknown packet")
	}
	raw, _ := row["reward_param"].(string)
	out := []systemPacketSlot{}
	for _, part := range strings.Split(raw, "|") {
		a := strings.Split(part, ";")
		if len(a) != 3 {
			return nil, Deny("invalid packet rewards")
		}
		pair := strings.Split(a[0], "=")
		if len(pair) != 2 {
			return nil, Deny("invalid packet reward")
		}
		item, er := strconv.ParseInt(pair[0], 10, 64)
		count, ec := strconv.ParseInt(pair[1], 10, 64)
		n, en := strconv.Atoi(a[2])
		if er != nil || ec != nil || en != nil || n < 1 || n > 100 || count < 1 || e.Config.Get("Item", item) == nil {
			return nil, Deny("invalid packet reward values")
		}
		for i := 0; i < n; i++ {
			out = append(out, systemPacketSlot{item, count})
		}
	}
	if len(out) == 0 || len(out) > 100 {
		return nil, Deny("invalid packet size")
	}
	return out, nil
}
func packetPublic(c *systemPacketRecord) any {
	return map[string]any{"packetId": c.PacketID, "configId": c.ConfigID, "param": c.Param, "senderId": c.SenderID, "expiredTime": c.ExpiredTime, "total": c.Total, "received": c.Received}
}
func (e *Engine) SystemRedPacket(world, actor, room *storage.Role, op, id string, channel int64) (any, error) {
	p, er := e.systemPacketPlayer(actor)
	if er != nil {
		return nil, er
	}
	book, er := readPrivate[*systemPacketWorld](world, systemPacketKey)
	if er != nil {
		return nil, er
	}
	if book == nil {
		book = &systemPacketWorld{Packets: map[string]*systemPacketStored{}}
	}
	for key, v := range book.Packets {
		if e.Sec()*1000 >= v.Detail.ExpiredTime+86400000 {
			delete(book.Packets, key)
		}
	}
	var out any = map[string]any{}
	if op == "abandon" {
		if _, ok := p.Pending[id]; !ok {
			return nil, Deny("pending packet unavailable")
		}
		delete(p.Pending, id)
	} else if op == "send" {
		pending, ok := p.Pending[id]
		if !ok {
			return nil, Deny("pending packet unavailable")
		}
		if channel != 1 && channel != 2 {
			return nil, Deny("packet channel unavailable")
		}
		wire := fmt.Sprintf("%d-", channel)
		scope, er := e.ChatScope(actor, wire)
		if er != nil {
			return nil, er
		}
		if room == nil || room.Account != scope {
			return nil, Deny("packet room mismatch")
		}
		union := int64(0)
		if channel == 2 {
			unions, er := ReadUnions(world)
			if er != nil {
				return nil, er
			}
			g := unions.ForRole(actor.ID)
			if g == nil || g.ID != Get(actor, 1052) || g.Members[actor.ID].Account != actor.Account {
				return nil, Deny("current union membership required")
			}
			union = g.ID
		}
		slots, er := e.systemPacketSlots(pending.ConfigID)
		if er != nil {
			return nil, er
		}
		if len(book.Packets) >= 10000 {
			return nil, Deny("active packet capacity")
		}
		c := systemPacketRecord{PacketID: id, ConfigID: pending.ConfigID, Param: pending.Param, SenderID: actor.ID, ExpiredTime: (e.Sec() + 3600) * 1000, Total: len(slots), Received: []systemPacketClaim{}, Slots: slots, Channel: channel, Union: union}
		book.Packets[id] = &systemPacketStored{Detail: c, Scope: scope}
		delete(p.Pending, id)
		h, er := readPrivate[*ChatHistory](room, "chat")
		if er != nil {
			return nil, er
		}
		if h == nil {
			h = &ChatHistory{}
		}
		h.Sequence++
		h.Messages = append(h.Messages, ChatMessage{ID: h.Sequence, RoomID: wire, SenderID: actor.ID, SendTime: e.Sec() * 1000, Content: strconv.FormatInt(c.ConfigID, 10), ContentType: 29, ExtraParams: id})
		limit := int(e.Config.Get("ChatChannel", channel).N("history_limit"))
		if limit < 1 || limit > 200 {
			limit = 100
		}
		if len(h.Messages) > limit {
			h.Messages = h.Messages[len(h.Messages)-limit:]
		}
		if er = writePrivate(room, "chat", h); er != nil {
			return nil, er
		}
		out = map[string]any{"data": packetPublic(&c)}
	} else if op == "open" || op == "draw" {
		stored := book.Packets[id]
		if stored == nil {
			return nil, systemPacketUnavailable()
		}
		c := &stored.Detail
		scope, er := e.ChatScope(actor, fmt.Sprintf("%d-", c.Channel))
		if er != nil || scope != stored.Scope {
			return nil, systemPacketUnavailable()
		}
		if c.Channel == 2 {
			u, er := ReadUnions(world)
			if er != nil {
				return nil, er
			}
			g := u.ForRole(actor.ID)
			if g == nil || g.ID != c.Union || g.Members[actor.ID].Account != actor.Account {
				return nil, systemPacketUnavailable()
			}
		}
		if op == "draw" {
			if e.Sec()*1000 >= c.ExpiredTime {
				return nil, Deny("red packet expired")
			}
			for _, v := range c.Received {
				if v.PlayerID == actor.ID {
					return nil, Deny("already drew red packet")
				}
			}
			limit := e.Config.Get("SystemRedPacket", c.ConfigID).N("daily_limit")
			if p.Counts[c.ConfigID] >= limit {
				return nil, Deny("red packet daily limit")
			}
			if len(c.Slots) == 0 {
				return nil, Deny("red packet exhausted")
			}
			roll, er := rand.Int(rand.Reader, big.NewInt(int64(len(c.Slots))))
			if er != nil {
				return nil, er
			}
			idx := int(roll.Int64())
			slot := c.Slots[idx]
			award := NewAward()
			if er = e.Grant(actor, award, slot.Item, slot.Count); er != nil {
				return nil, er
			}
			c.Slots = append(c.Slots[:idx], c.Slots[idx+1:]...)
			c.Received = append(c.Received, systemPacketClaim{PlayerID: actor.ID, AwardData: award, Time: e.Sec() * 1000})
			p.Counts[c.ConfigID]++
			actor.Set(Key(62001, c.ConfigID), p.Counts[c.ConfigID])
		}
		out = map[string]any{"data": packetPublic(c), "todayDrawCount": p.Counts[c.ConfigID]}
		if op == "draw" {
			out.(map[string]any)["awardData"] = c.Received[len(c.Received)-1].AwardData
		}
	} else {
		return nil, Deny("unknown packet operation")
	}
	if er = writePrivate(actor, systemPacketKey, p); er != nil {
		return nil, er
	}
	if er = writePrivate(world, systemPacketKey, book); er != nil {
		return nil, er
	}
	return out, nil
}
func systemPacketUnavailable() error { return Deny("red packet unavailable") }
