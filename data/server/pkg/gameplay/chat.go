package gameplay

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"unicode/utf8"
)

type ChatMessage struct {
	FriendPlayerID int64  `json:"friendPlayerId,omitempty" msgpack:"friendPlayerId,omitempty"`
	ID             int64  `json:"id" msgpack:"id"`
	RoomID         string `json:"roomId" msgpack:"roomId"`
	SenderID       int64  `json:"senderId" msgpack:"senderId"`
	SendTime       int64  `json:"sendTime" msgpack:"sendTime"`
	Content        string `json:"content" msgpack:"content"`
	ContentType    int64  `json:"contentType" msgpack:"contentType"`
	ExtraParams    any    `json:"extraParams" msgpack:"extraParams"`
}
type ChatHistory struct {
	Sequence int64
	Messages []ChatMessage
}

type ChatBlackPlayer struct {
	PlayerID int64 `json:"playerId" msgpack:"playerId"`
	ServerID int64 `json:"serverId" msgpack:"serverId"`
}

func ChatBlackList(r *storage.Role) ([]ChatBlackPlayer, error) {
	list, err := readPrivate[[]ChatBlackPlayer](r, "chat:blacklist")
	if list == nil {
		list = []ChatBlackPlayer{}
	}
	return list, err
}

func (e *Engine) ChatBlackChange(r *storage.Role, add *ChatBlackPlayer, remove []int64) ([]ChatBlackPlayer, error) {
	list, err := ChatBlackList(r)
	if err != nil {
		return nil, err
	}
	if add != nil {
		if add.PlayerID <= 0 || add.PlayerID == r.ID || add.ServerID <= 0 {
			return nil, Deny("invalid blacklist target")
		}
		for _, p := range list {
			if p.PlayerID == add.PlayerID {
				return list, nil
			}
		}
		if len(list) >= int(e.Config.Constants.N("BLACKLIST_MAXNUM")) {
			return nil, Deny("blacklist full")
		}
		list = append(list, *add)
	} else {
		removed := map[int64]bool{}
		for _, id := range remove {
			removed[id] = true
		}
		out := []ChatBlackPlayer{}
		for _, p := range list {
			if !removed[p.PlayerID] {
				out = append(out, p)
			}
		}
		list = out
	}
	return list, writePrivate(r, "chat:blacklist", list)
}

func ChatFilter(r *storage.Role, list []ChatMessage) ([]ChatMessage, error) {
	black, err := ChatBlackList(r)
	if err != nil {
		return nil, err
	}
	blocked := map[int64]bool{}
	for _, p := range black {
		blocked[p.PlayerID] = true
	}
	out := []ChatMessage{}
	for _, msg := range list {
		if !blocked[msg.SenderID] {
			out = append(out, msg)
		}
	}
	return out, nil
}

// Client room IDs omit the server and union identity. Those are resolved from
// committed role state, never accepted from a public room name.
func (e *Engine) ChatScope(r *storage.Role, wire string) (string, error) {
	if wire == "1005-867" {
		if Get(r, Key(2004, 8030)) == 0 || Get(r, 1061) <= 0 {
			return "", Deny("west land notice locked")
		}
		start, _, show := e.activityPeriod()
		if e.Sec() < start || e.Sec() >= show {
			return "", Deny("west land notice expired")
		}
		return fmt.Sprintf("\x00chat/west-land/notice/%d/%d", Get(r, 1061), start), nil
	}
	if wire == "1005-839" || wire == "1005-847" {
		activity := strings.TrimPrefix(wire, "1005-")
		scope, err := e.ChatScope(r, "3-"+activity)
		if err != nil {
			return "", err
		}
		return scope + "/notice", nil
	}
	if wire == "3-866" || strings.HasPrefix(wire, "1004-866,") {
		return e.FourSeaLocalChatScope(r, wire)
	}
	if wire == "3-847" || wire == "3-845" || wire == "3-863" || wire == "3-865" {
		id, name := TransportActivityID, "transport"
		if wire == "3-863" {
			id, name = FiveHillActivityID, "five-hill"
		}
		if wire == "3-865" {
			id, name = 865, "evergrande"
		}
		if wire == "3-845" {
			id, name = KyotoActivityID, "kyoto"
		}
		d, err := e.genericDefinition(r, id)
		if err != nil || !d.Publish || Get(r, 1061) <= 0 {
			return "", Deny(name + " activity chat unavailable")
		}
		start, _, showEnd := e.activityPeriod()
		if now := e.Sec(); now < start || now >= showEnd {
			return "", Deny(name + " activity chat expired")
		}
		return fmt.Sprintf("\x00chat/%s/activity/%d/%d", name, Get(r, 1061), start), nil
	}
	if wire == "3-838" {
		d, err := e.genericDefinition(r, WithYouActivityID)
		if err != nil || !d.Publish || Get(r, 1061) <= 0 {
			return "", Deny("with-you activity chat unavailable")
		}
		start, _, showEnd := e.activityPeriod()
		if now := e.Sec(); now < start || now >= showEnd {
			return "", Deny("with-you activity chat expired")
		}
		return fmt.Sprintf("\x00chat/with-you/activity/%d/%d", Get(r, 1061), start), nil
	}
	if wire == "3-854" {
		d, err := e.genericDefinition(r, FeastActivityID)
		if err != nil || !d.Publish || Get(r, 1061) <= 0 {
			return "", Deny("feast activity chat unavailable")
		}
		start, _, showEnd := e.activityPeriod()
		if now := e.Sec(); now < start || now >= showEnd {
			return "", Deny("feast activity chat expired")
		}
		return fmt.Sprintf("\x00chat/feast/activity/%d/%d", Get(r, 1061), start), nil
	}
	if wire == "1005-841" {
		return e.RocketNoticeScope(r)
	}
	if wire == "1005-817" {
		return e.JoyLifeSkyTreasureScope(r)
	}
	if wire == "3-815" {
		if Get(r, Key(2004, 1034)) == 0 || Get(r, 1061) <= 0 {
			return "", Deny("peak activity chat locked")
		}
		start, _, _ := e.activityPeriod()
		return fmt.Sprintf("\x00chat/peak/activity/%d/%d", Get(r, 1061), start), nil
	}
	if wire == "3-839" {
		if Get(r, Key(2004, 8031)) == 0 || Get(r, 1061) <= 0 {
			return "", Deny("cast sword chat locked")
		}
		start, _, _ := e.activityPeriod()
		return fmt.Sprintf("\x00chat/cast-sword/activity/%d/%d", Get(r, 1061), start), nil
	}
	if wire == "3-819" {
		if Get(r, Key(2004, 6160)) == 0 || Get(r, 1061) <= 0 {
			return "", Deny("wonderland activity chat locked")
		}
		start, _, _ := e.activityPeriod()
		return fmt.Sprintf("\x00chat/wonderland/activity/%d/%d", Get(r, 1061), start), nil
	}
	if wire == "3-818" {
		if Get(r, Key(2004, 8022)) == 0 || Get(r, 1061) <= 0 {
			return "", Deny("chaos activity chat locked")
		}
		start, _, _ := e.activityPeriod()
		return fmt.Sprintf("\x00chat/chaos/activity/%d/%d", Get(r, 1061), start), nil
	}
	if wire == "3-817" || strings.HasPrefix(wire, "1004-817,") {
		return e.JoyLifeSkyChatScope(r, wire)
	}
	if wire == "3-816" {
		return e.JoyLifeCivilChatScope(r, wire)
	}
	if wire == "3-814" {
		return e.JoyLifeActivityChatScope(r)
	}
	if strings.HasPrefix(wire, "1004-816,") {
		return e.JoyLifeCivilChatScope(r, wire)
	}
	if strings.HasPrefix(wire, "1004-") {
		return e.JoyLifeChatScope(r, wire)
	}
	if strings.HasPrefix(wire, "3-813") {
		return e.YanFireChatScope(r, wire)
	}
	if wire == "3-812" {
		return e.SixCampActivityChatScope(r, wire)
	}
	if strings.HasPrefix(wire, "1019-") {
		if _, err := ChatPrivatePeer(r.ID, wire); err != nil {
			return "", err
		}
		if Get(r, 1061) <= 0 {
			return "", Deny("invalid chat server")
		}
		return fmt.Sprintf("\x00chat/%d/%s", Get(r, 1061), wire), nil
	}
	parts := strings.Split(wire, "-")
	if len(parts) != 2 || parts[1] != "" {
		return "", Deny("unsupported chat room arguments")
	}
	channel, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || strconv.FormatInt(channel, 10) != parts[0] {
		return "", Deny("invalid chat channel")
	}
	scope := Get(r, 1061)
	if scope <= 0 {
		return "", Deny("invalid chat server")
	}
	switch channel {
	case 1, 3, 4, 6:
	case 2:
		scope = Get(r, 1052)
		if scope <= 0 {
			return "", Deny("join a union before chatting")
		}
	case 16801:
		if Get(r, Key(2004, 168)) == 0 {
			return "", Deny("ceremony chat locked")
		}
	case 99801:
		if Get(r, Key(2004, 998)) == 0 {
			return "", Deny("trade chat locked")
		}
	case 1014:
		if Get(r, Key(2004, 6141)) == 0 {
			return "", Deny("sea trade chat locked")
		}
	default:
		return "", Deny("chat channel not available")
	}
	return fmt.Sprintf("\x00chat/%d/%d/%d", Get(r, 1061), channel, scope), nil
}
func ChatInitial(account string) *storage.Role {
	h := sha256.Sum256([]byte(account))
	return &storage.Role{Account: account, ID: int64(binary.BigEndian.Uint64(h[:8]) & ((1 << 52) - 1)), Attributes: map[string]any{}}
}
func ChatRead(room *storage.Role, after int64) ([]ChatMessage, int64, error) {
	h, err := readPrivate[ChatHistory](room, "chat")
	if err != nil {
		return nil, 0, err
	}
	list := []ChatMessage{}
	for _, msg := range h.Messages {
		if msg.ID > after {
			list = append(list, msg)
		}
	}
	return list, h.Sequence, nil
}
func (e *Engine) ChatSend(room, r *storage.Role, wire, content string, kind int64) (ChatMessage, error) {
	return e.chatSend(room, r, wire, content, kind, false)
}
func (e *Engine) chatSend(room, r *storage.Role, wire, content string, kind int64, verifiedShare bool, skyWorld ...*storage.Role) (ChatMessage, error) {
	var empty ChatMessage
	if e != nil && e.ChatClosed {
		return empty, Deny("聊天已关闭")
	}
	scope, err := e.ChatScope(r, wire)
	if len(skyWorld) == 1 {
		scope, err = e.SkyBattleChatScope(skyWorld[0], r, wire)
	}
	if err != nil {
		return empty, err
	}
	if scope != room.Account {
		return empty, Deny("chat membership changed")
	}
	peer := int64(0)
	if strings.HasPrefix(wire, "1019-") {
		peer, err = ChatPrivatePeer(r.ID, wire)
		if err != nil {
			return empty, err
		}
		if Get(r, Key(2004, 6400)) == 0 {
			friend, err := EmbassyFriend(r, peer)
			if err != nil {
				return empty, err
			}
			if !friend {
				return empty, Deny("private chat locked")
			}
		}
	}
	if wire == "4-" || wire == "6-" || strings.HasPrefix(wire, "1005-") {
		return empty, Deny("system channel is read-only")
	}
	maxContent := int(e.Config.Constants.N("CHAT_SEND_MAX"))
	if verifiedShare {
		maxContent = 500
	}
	if !utf8.ValidString(content) || strings.TrimSpace(content) == "" || utf8.RuneCountInString(content) > maxContent {
		return empty, Deny("invalid chat content length")
	}
	if kind != 1 && kind != 2 && !(verifiedShare && kind == 15) {
		return empty, Deny("unsupported chat content type")
	}
	if kind == 2 {
		id, err := strconv.ParseInt(content, 10, 64)
		if err != nil || e.Config.Get("ChatEmote", id) == nil {
			return empty, Deny("unknown chat emote")
		}
	}
	// Local compatibility limit; the client supplies no durable retry identity.
	if last := state(r)["chat:last-send"]; last > 0 && e.Sec()-last < 1 {
		return empty, Deny("chat too frequent")
	}
	h, err := readPrivate[ChatHistory](room, "chat")
	if err != nil {
		return empty, err
	}
	h.Sequence++
	msg := ChatMessage{ID: h.Sequence, RoomID: wire, SenderID: r.ID, SendTime: e.Sec() * 1000, Content: content, ContentType: kind, ExtraParams: []any{}}
	msg.FriendPlayerID = peer
	h.Messages = append(h.Messages, msg)
	channel, _ := strconv.ParseInt(strings.TrimSuffix(wire, "-"), 10, 64)
	if peer > 0 {
		channel = 1019
	}
	limit := int(e.Config.Get("ChatChannel", channel).N("history_limit"))
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if len(h.Messages) > limit {
		h.Messages = h.Messages[len(h.Messages)-limit:]
	}
	if err = writePrivate(room, "chat", h); err != nil {
		return empty, err
	}
	state(r)["chat:last-send"] = e.Sec()
	return msg, nil
}
