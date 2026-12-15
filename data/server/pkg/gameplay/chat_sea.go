package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

type SeaChatReference struct {
	ShipID, PlayerID, UnionID int64
	UUID                      string
}

func ParseSeaChat(content string) (SeaChatReference, error) {
	var ref SeaChatReference
	p := strings.Split(content, "|")
	if len(p) != 5 || len(content) > 500 || len(p[3]) < 1 || len(p[3]) > 160 || (p[4] != "undefined" && p[4] != "null" && p[4] != "") {
		return ref, Deny("invalid personal ship share")
	}
	var err error
	ref.ShipID, err = strconv.ParseInt(p[0], 10, 64)
	if err != nil || ref.ShipID < 1 {
		return ref, Deny("invalid shared ship")
	}
	ref.PlayerID, err = strconv.ParseInt(p[1], 10, 64)
	if err != nil || ref.PlayerID < 1 || ref.PlayerID > 9007199254740991 {
		return ref, Deny("invalid shared owner")
	}
	if p[2] != "null" && p[2] != "undefined" && p[2] != "" {
		ref.UnionID, err = strconv.ParseInt(p[2], 10, 64)
		if err != nil || ref.UnionID < 0 {
			return ref, Deny("invalid shared union")
		}
	}
	ref.UUID = p[3]
	return ref, nil
}

// Uses the authoritative owner's voyage inside the room/sender/owner transaction.
func (e *Engine) SeaChatShare(room, r, target *storage.Role, wire, content string) (ChatMessage, error) {
	var empty ChatMessage
	ref, err := ParseSeaChat(content)
	if err != nil {
		return empty, err
	}
	if Get(r, Key(2004, 6141)) == 0 || target.ID != ref.PlayerID || Get(target, 1061) != Get(r, 1061) {
		return empty, Deny("shared ship unavailable")
	}
	channel := int64(0)
	switch wire {
	case "1-":
		channel = 1
	case "2-":
		channel = 2
	case "1014-":
		channel = 1014
	default:
		return empty, Deny("unsupported ship share channel")
	}
	if ref.UnionID != 0 && ref.UnionID != Get(target, 1052) {
		return empty, Deny("shared union changed")
	}
	s, err := seaState(target)
	if err != nil {
		return empty, err
	}
	var ship *SeaShip
	for _, v := range s.Ships {
		if v.UUID == ref.UUID && v.StartTime > 0 {
			ship = v
			break
		}
	}
	if ship == nil || ship.ShipID != ref.ShipID || ship.EndTime-e.Sec()*1000 < 1000*e.Config.Constants.N("SEA_TRADE_REFRESH_TIME_LIMIT") || ship.EndTime <= e.Sec()*1000 {
		return empty, Deny("shared voyage expired or changed")
	}
	if ship.BattleNum >= e.Config.Get("SeaTradeShip", ship.ShipID).N("robTimes") {
		return empty, Deny("shared ship has no robbery attempts")
	}
	if last := Get(r, Key(12309, channel)); last > 0 && e.Sec()*1000 < last+1000*e.Config.Constants.N("SEA_TRADE_SHARE_CD") {
		return empty, Deny("ship share cooldown")
	}
	canonical := fmt.Sprintf("%d|%d|%d|%s|undefined", ship.ShipID, target.ID, Get(target, 1052), ship.UUID)
	msg, err := e.chatSend(room, r, wire, canonical, 15, true)
	if err != nil {
		return empty, err
	}
	r.Set(Key(12309, channel), e.Sec()*1000)
	return msg, nil
}
