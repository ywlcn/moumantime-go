package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// Age announcements share the server-owned channel consumed by the actual UI.
func (e *Engine) RunMaAge(room, r *storage.Role, previous int64) error {
	age := Get(r, 1007)
	if age <= previous {
		return nil
	}
	var tid int64
	for _, row := range e.Config.Tables["RunMa"] {
		if row.N("type") == 1 && row.N("arg") == age {
			tid = row.N("tid")
			break
		}
	}
	if tid == 0 {
		return nil
	}
	scope, err := e.ChatScope(r, "6-")
	if err != nil {
		return err
	}
	if scope != room.Account {
		return Deny("announcement server changed")
	}
	h, err := readPrivate[ChatHistory](room, "chat")
	if err != nil {
		return err
	}
	h.Sequence++
	h.Messages = append(h.Messages, ChatMessage{ID: h.Sequence, RoomID: "6-", SenderID: r.ID, SendTime: e.Sec() * 1000, Content: fmt.Sprintf("%d|%d", r.ID, tid), ContentType: 1, ExtraParams: []any{}})
	limit := int(e.Config.Get("ChatChannel", 6).N("history_limit"))
	if limit <= 0 {
		return Deny("invalid announcement history limit")
	}
	if len(h.Messages) > limit {
		h.Messages = h.Messages[len(h.Messages)-limit:]
	}
	r.Set(12061, h.Sequence)
	return writePrivate(room, "chat", h)
}

func (e *Engine) RunMaList(room *storage.Role, after int64) ([]any, int64, error) {
	if after < 0 {
		return nil, 0, Deny("invalid announcement cursor")
	}
	list, last, err := ChatRead(room, after)
	if err != nil {
		return nil, 0, err
	}
	out := []any{}
	for _, msg := range list {
		parts := strings.Split(msg.Content, "|")
		if len(parts) < 2 {
			return nil, 0, fmt.Errorf("invalid persisted announcement")
		}
		tid, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || e.Config.Get("RunMa", tid) == nil {
			return nil, 0, fmt.Errorf("unknown persisted announcement")
		}
		args := append([]string{parts[0]}, parts[2:]...)
		out = append(out, map[string]any{"index": msg.ID, "tid": tid, "args": args})
	}
	return out, last, nil
}
