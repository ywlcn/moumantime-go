package gameplay

import "shiguang/pkg/storage"

// Call inside the transaction that commits the originating business action.
// Chat polling reads only committed history and rechecks the recipient scope.
func (e *Engine) appendActivityNotice(room, actor *storage.Role, wire string, kind int64, content string, extra any) error {
	scope, err := e.ChatScope(actor, wire)
	if err != nil {
		return err
	}
	if room == nil || room.Account != scope {
		return Deny("activity notice scope changed")
	}
	h, err := readPrivate[ChatHistory](room, "chat")
	if err != nil {
		return err
	}
	h.Sequence++
	h.Messages = append(h.Messages, ChatMessage{ID: h.Sequence, RoomID: wire, SenderID: actor.ID, SendTime: e.Sec() * 1000, ContentType: kind, Content: content, ExtraParams: extra})
	if len(h.Messages) > 100 {
		h.Messages = h.Messages[len(h.Messages)-100:]
	}
	return writePrivate(room, "chat", h)
}
