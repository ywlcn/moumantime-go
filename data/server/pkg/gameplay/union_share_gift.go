package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// WarMassSettlement is the authoritative mass-combat journal contract.
// Only server settlement may create it; never accept a client-supplied result.
type WarMassSettlement struct {
	ID, UnionID, SenderID, EventTid, CompletedMS int64
	Win                                          bool
	Report                                       string
	Members                                      map[int64]bool
	GiftID                                       int64
}
type UnionShareReceipt struct {
	PlayerID int64  `json:"playerId"`
	Time     int64  `json:"time"`
	Award    *Award `json:"awardData"`
}
type UnionShareEntry struct {
	ID, UnionID, SenderID, SourceMassID, SendTime, ExpireTime int64
	Eligible                                                  map[int64]bool
	Receipts                                                  []UnionShareReceipt
}
type UnionShareLedger struct {
	LastID  int64
	Entries map[int64]*UnionShareEntry
}

type UnionShareDelivery struct {
	Account string
	OpCode  int
	Data    any
}

// UnionSharePush is an internal queue marker, never a wire payload. Refresh at
// drain time so concurrent claims cannot restore a stale selfState of zero.
type UnionSharePush struct {
	World    string
	GiftID   int64
	FullView bool
}

func RefreshUnionShareGiftPush(shared, actor *storage.Role, notice *UnionSharePush) (any, error) {
	v, err := readUnionShareLedger(shared)
	if err != nil {
		return nil, err
	}
	g := v.Entries[notice.GiftID]
	if g == nil {
		return nil, Deny("union gift notification missing")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	union := u.ForRole(actor.ID)
	view := unionShareView(g, actor.ID, false)
	if union == nil || union.ID != g.UnionID {
		view["selfState"] = int64(2)
	}
	if notice.FullView {
		list := []any{}
		if union != nil && union.ID == g.UnionID {
			list = append(list, view)
		}
		return map[string]any{"full": false, "giftList": list}, nil
	}
	return map[string]any{"giftId": g.ID, "selfState": view["selfState"], "receiveList": g.Receipts}, nil
}

// UnionShareGiftDeliveries reads the committed transaction snapshot. The adapter
// must enqueue these only after TransactionMany returns successfully.
func UnionShareGiftDeliveries(shared *storage.Role, giftID int64, fullView bool) ([]UnionShareDelivery, error) {
	v, err := readUnionShareLedger(shared)
	if err != nil {
		return nil, err
	}
	g := v.Entries[giftID]
	if g == nil {
		return nil, Deny("unknown union gift notification")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	union := u.Guilds[g.UnionID]
	if union == nil {
		return nil, nil
	}
	ids := make([]int64, 0, len(union.Members))
	for id := range union.Members {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]UnionShareDelivery, 0, len(ids))
	for _, id := range ids {
		member := union.Members[id]
		if member.Account == "" {
			continue
		}
		view := unionShareView(g, id, false)
		code := 611952
		var data any = map[string]any{"giftId": giftID, "selfState": view["selfState"], "receiveList": g.Receipts}
		if fullView {
			code = 611951
			data = map[string]any{"full": false, "giftList": []any{view}}
		}
		out = append(out, UnionShareDelivery{Account: member.Account, OpCode: code, Data: data})
	}
	return out, nil
}

func readUnionShareLedger(shared *storage.Role) (*UnionShareLedger, error) {
	v, err := readPrivate[*UnionShareLedger](shared, "war:share-gifts")
	if v == nil {
		v = &UnionShareLedger{}
	}
	if v.Entries == nil {
		v.Entries = map[int64]*UnionShareEntry{}
	}
	return v, err
}

// PublishUnionMassGift consumes only an existing successful mass journal entry.
// Call inside the same world/actor transaction as actual combat settlement.
func (e *Engine) PublishUnionMassGift(shared *storage.Role, massID int64) (int64, error) {
	settlements, err := readPrivate[map[int64]*WarMassSettlement](shared, "war:mass-settlements")
	if err != nil {
		return 0, err
	}
	m := settlements[massID]
	if m == nil || !m.Win || m.Report == "" || m.CompletedMS <= 0 || m.CompletedMS > e.Sec()*1000 {
		return 0, Deny("actual winning mass settlement required")
	}
	if m.GiftID > 0 {
		return m.GiftID, nil
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return 0, err
	}
	union := unions.Guilds[m.UnionID]
	if union == nil || !m.Members[m.SenderID] {
		return 0, Deny("actual mass sender required")
	}
	if _, ok := union.Members[m.SenderID]; !ok {
		return 0, Deny("mass sender no longer in union")
	}
	// Event identity comes from the settled server encounter.
	if m.EventTid <= 0 {
		return 0, Deny("mass event required")
	}
	v, err := readUnionShareLedger(shared)
	if err != nil {
		return 0, err
	}
	id := max(v.LastID+1, m.CompletedMS)
	if id > 9007199254740991 {
		return 0, Deny("gift id overflow")
	}
	eligible := map[int64]bool{}
	for role := range union.Members {
		eligible[role] = true
	}
	v.Entries[id] = &UnionShareEntry{ID: id, UnionID: m.UnionID, SenderID: m.SenderID, SourceMassID: massID, SendTime: m.CompletedMS, ExpireTime: m.CompletedMS + 43200000, Eligible: eligible, Receipts: []UnionShareReceipt{}}
	v.LastID = id
	m.GiftID = id
	if err = writePrivate(shared, "war:mass-settlements", settlements); err != nil {
		return 0, err
	}
	return id, writePrivate(shared, "war:share-gifts", v)
}
func unionShareView(g *UnionShareEntry, role int64, detail bool) map[string]any {
	state := int64(0)
	if !g.Eligible[role] {
		state = 2
	}
	for _, r := range g.Receipts {
		if r.PlayerID == role {
			state = 1
			break
		}
	}
	out := map[string]any{"giftId": g.ID, "unionId": g.UnionID, "senderId": g.SenderID, "type": int64(1), "sendTime": g.SendTime, "expireTime": g.ExpireTime, "selfState": state}
	if detail {
		out["receiveList"] = g.Receipts
	}
	return out
}
func (e *Engine) UnionShareGift(shared, actor *storage.Role, op string, unionID, giftID int64) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war gift locked")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	union := unions.ForRole(actor.ID)
	if union == nil || union.ID != unionID {
		return nil, Deny("union gift membership changed")
	}
	v, err := readUnionShareLedger(shared)
	if err != nil {
		return nil, err
	}
	if op == "login" {
		ids := []int64{}
		for id, g := range v.Entries {
			if g.UnionID == unionID && g.ExpireTime > e.Sec()*1000 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for _, id := range ids {
			list = append(list, unionShareView(v.Entries[id], actor.ID, false))
		}
		return map[string]any{"ret": int64(0), "unionId": unionID, "giftList": list}, nil
	}
	g := v.Entries[giftID]
	if g == nil || g.UnionID != unionID {
		return nil, Deny("unknown union gift")
	}
	if op == "get" {
		return map[string]any{"ret": int64(0), "detail": unionShareView(g, actor.ID, true)}, nil
	}
	if op != "receive" {
		return nil, Deny("unknown union gift operation")
	}
	if Get(actor, Key(2004, 5077)) == 0 || !g.Eligible[actor.ID] || g.ExpireTime <= e.Sec()*1000 {
		return nil, Deny("union gift not claimable")
	}
	for _, r := range g.Receipts {
		if r.PlayerID == actor.ID {
			return nil, Deny("union gift already received")
		}
	}
	// Authorized local simulation rule: ten yuanbao per eligible actual member,
	// twelve-hour lifetime. This does not assert the original service's amount.
	award := NewAward()
	if err = e.Grant(actor, award, 101000, 10); err != nil {
		return nil, err
	}
	g.Receipts = append(g.Receipts, UnionShareReceipt{PlayerID: actor.ID, Time: e.Sec() * 1000, Award: award})
	if err = writePrivate(shared, "war:share-gifts", v); err != nil {
		return nil, err
	}
	return map[string]any{"ret": int64(0), "unionId": unionID, "giftId": giftID, "detail": unionShareView(g, actor.ID, true)}, nil
}
