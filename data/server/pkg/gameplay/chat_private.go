package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type ChatUnread struct {
	FriendPlayerID int64 `json:"friendPlayerId" msgpack:"friendPlayerId"`
	LastSendTime   int64 `json:"lastSendTime" msgpack:"lastSendTime"`
	UnreadCount    int64 `json:"unreadCount" msgpack:"unreadCount"`
}
type privateChatEntry struct {
	Sequence int64
	Message  ChatMessage
}
type privateChatInbox struct {
	Sequence int64
	Messages []privateChatEntry
	Friends  map[int64]ChatUnread
}

func ChatPrivatePeer(self int64, wire string) (int64, error) {
	if !strings.HasPrefix(wire, "1019-") {
		return 0, Deny("invalid private room")
	}
	p := strings.Split(strings.TrimPrefix(wire, "1019-"), ",")
	if len(p) != 2 {
		return 0, Deny("invalid private participants")
	}
	a, e1 := strconv.ParseInt(p[0], 10, 64)
	b, e2 := strconv.ParseInt(p[1], 10, 64)
	if e1 != nil || e2 != nil || a <= 0 || b <= a || b > 9007199254740991 || fmt.Sprintf("1019-%d,%d", a, b) != wire {
		return 0, Deny("invalid private participants")
	}
	if self == a {
		return b, nil
	}
	if self == b {
		return a, nil
	}
	return 0, Deny("private room access denied")
}

func (e *Engine) chatRetentionStart() int64 {
	days := e.Config.Constants.N("FRIEND_CHAT_LIMIT_TIME")
	if days < 1 {
		days = 7
	}
	return (e.Sec()/86400 - days - 1) * 86400000
}

func (e *Engine) ChatPrivateUnread(r *storage.Role) ([]ChatUnread, int64, error) {
	in, err := readPrivate[privateChatInbox](r, "chat:private")
	if err != nil {
		return nil, 0, err
	}
	black, err := ChatBlackList(r)
	if err != nil {
		return nil, 0, err
	}
	blocked := map[int64]bool{}
	for _, p := range black {
		blocked[p.PlayerID] = true
	}
	out := []ChatUnread{}
	for id, v := range in.Friends {
		if v.LastSendTime >= e.chatRetentionStart() && !blocked[id] {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastSendTime == out[j].LastSendTime {
			return out[i].FriendPlayerID < out[j].FriendPlayerID
		}
		return out[i].LastSendTime < out[j].LastSendTime
	})
	return out, in.Sequence, nil
}

func ChatPrivateClear(r *storage.Role, wire string) error {
	id, err := ChatPrivatePeer(r.ID, wire)
	if err != nil {
		return err
	}
	in, err := readPrivate[privateChatInbox](r, "chat:private")
	if err != nil {
		return err
	}
	if v, ok := in.Friends[id]; ok {
		v.UnreadCount = 0
		in.Friends[id] = v
	}
	return writePrivate(r, "chat:private", in)
}

func (e *Engine) ChatPrivateRead(r *storage.Role, after int64) ([]ChatMessage, int64, error) {
	in, err := readPrivate[privateChatInbox](r, "chat:private")
	if err != nil {
		return nil, 0, err
	}
	out := []ChatMessage{}
	for _, entry := range in.Messages {
		if entry.Sequence > after && entry.Message.SendTime >= e.chatRetentionStart() {
			out = append(out, entry.Message)
		}
	}
	out, err = ChatFilter(r, out)
	return out, in.Sequence, err
}

// All three records must be held by the caller's transaction. Room history,
// both live inboxes and the recipient's unread count commit together.
func (e *Engine) ChatPrivateSend(room, r, target *storage.Role, wire, content string, kind int64) (ChatMessage, int64, error) {
	var empty ChatMessage
	if e != nil && e.ChatClosed {
		return empty, 0, Deny("聊天已关闭")
	}
	peer, err := ChatPrivatePeer(r.ID, wire)
	if err != nil {
		return empty, 0, err
	}
	if target.ID != peer || target.Account == r.Account || Get(target, 1061) != Get(r, 1061) {
		return empty, 0, Deny("private target unavailable")
	}
	if Get(r, Key(2004, 6400)) == 0 {
		friend, er := EmbassyFriend(target, r.ID)
		if er != nil {
			return empty, 0, er
		}
		if !friend {
			return empty, 0, Deny("reciprocal embassy relation required")
		}
	}
	for _, pair := range [][2]*storage.Role{{r, target}, {target, r}} {
		list, er := ChatBlackList(pair[0])
		if er != nil {
			return empty, 0, er
		}
		for _, p := range list {
			if p.PlayerID == pair[1].ID {
				return empty, 0, Deny("private target unavailable")
			}
		}
	}
	msg, err := e.ChatSend(room, r, wire, content, kind)
	if err != nil {
		return empty, 0, err
	}
	var before int64
	for _, owner := range []*storage.Role{r, target} {
		in, er := readPrivate[privateChatInbox](owner, "chat:private")
		if er != nil {
			return empty, 0, er
		}
		if in.Friends == nil {
			in.Friends = map[int64]ChatUnread{}
		}
		for id, v := range in.Friends {
			if v.LastSendTime < e.chatRetentionStart() {
				delete(in.Friends, id)
			}
		}
		other := target.ID
		if owner.ID == target.ID {
			other = r.ID
		} else {
			before = in.Sequence
		}
		v, exists := in.Friends[other]
		if !exists && len(in.Friends) >= 200 {
			return empty, 0, Deny("private contact limit reached")
		}
		v.FriendPlayerID = other
		v.LastSendTime = msg.SendTime
		if owner.ID != msg.SenderID {
			v.UnreadCount++
		}
		in.Friends[other] = v
		in.Sequence++
		in.Messages = append(in.Messages, privateChatEntry{Sequence: in.Sequence, Message: msg})
		if len(in.Messages) > 200 {
			in.Messages = in.Messages[len(in.Messages)-200:]
		}
		if er = writePrivate(owner, "chat:private", in); er != nil {
			return empty, 0, er
		}
	}
	return msg, before, nil
}
