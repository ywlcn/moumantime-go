package message

import (
	"encoding/json"
	"shiguang/pkg/gameplay"
	"shiguang/proto"
)

// Each connection owns its mailbox view. A committed mailbox is the source of
// truth, including deliveries made by another process or while a queue is full.
// The gateway serializes this poll with requests and writes; no Session lock is
// needed and an old notification can never restore an old attachment state.
func (c *Context) PollRealtime(s *Session) ([]proto.Push, error) {
	if !s.Authenticated || c.Engine == nil || c.Store == nil || (s.CheckAuth != nil && !s.CheckAuth()) {
		return nil, nil
	}
	r, err := c.Store.LoadPrivateData(s.Account, "mailbox")
	if err != nil {
		return nil, err
	}
	if r == nil || r.ID != s.RoleID {
		return nil, nil
	}
	list, err := c.Engine.MailList(r)
	if err != nil {
		return nil, err
	}
	known := mailView(list)
	delta := []*gameplay.Mail{}
	for _, mail := range list {
		if known[mail.UID] != s.MailKnown[mail.UID] {
			delta = append(delta, mail)
		}
	}
	removed := false
	for uid := range s.MailKnown {
		if _, exists := known[uid]; !exists {
			removed = true
			break
		}
	}
	s.MailKnown = known
	if removed {
		// 552 upserts only. A deletion/expiry requires the native full snapshot.
		return []proto.Push{{Sequence: -3, OpCode: 551, Data: map[string]any{"mailList": list}}}, nil
	}
	if len(delta) == 0 {
		return nil, nil
	}
	return []proto.Push{{Sequence: -3, OpCode: 552, Data: map[string]any{"mailList": delta}}}, nil
}

func mailView(list []*gameplay.Mail) map[int64]string {
	view := make(map[int64]string, len(list))
	for _, mail := range list {
		// Mail contains only scalars and integer award slices, so it is always
		// JSON encodable. Do not include the client's derived red-dot counter.
		data, _ := json.Marshal(mail)
		view[mail.UID] = string(data)
	}
	return view
}

func rememberMailFrames(s *Session, pushes []proto.Push) {
	for _, push := range pushes {
		if push.OpCode != 551 && push.OpCode != 552 {
			continue
		}
		data, ok := push.Data.(map[string]any)
		if !ok {
			continue
		}
		list, ok := data["mailList"].([]*gameplay.Mail)
		if !ok {
			continue
		}
		if push.OpCode == 551 {
			s.MailKnown = mailView(list)
		} else {
			if s.MailKnown == nil {
				s.MailKnown = map[int64]string{}
			}
			for id, value := range mailView(list) {
				s.MailKnown[id] = value
			}
		}
	}
}
