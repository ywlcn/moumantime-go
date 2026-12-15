package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type Mail struct {
	UID      int64  `json:"uid" msgpack:"uid"`
	TID      int64  `json:"tid" msgpack:"tid"`
	SendTime int64  `json:"sendTime" msgpack:"sendTime"`
	Content  string `json:"content" msgpack:"content"`
	Read     bool   `json:"read" msgpack:"read"`
	Rewarded bool   `json:"rewarded" msgpack:"rewarded"`
	Annexes  *Award `json:"annexes,omitempty" msgpack:"annexes,omitempty"`
}
type Mailbox struct {
	Sequence  int64
	Entries   map[int64]*Mail
	Delivered map[string]int64
}

func readMailbox(r *storage.Role) (*Mailbox, error) {
	s, err := readPrivate[*Mailbox](r, "mailbox")
	if err != nil {
		return nil, err
	}
	if s == nil {
		s = &Mailbox{}
	}
	if s.Entries == nil {
		s.Entries = map[int64]*Mail{}
	}
	if s.Delivered == nil {
		s.Delivered = map[string]int64{}
	}
	return s, nil
}
func (e *Engine) mailActive(m *Mail) bool {
	if m == nil {
		return false
	}
	row := e.Config.Get("Mail", m.TID)
	return row != nil && (row.N("duration") <= 0 || m.SendTime/1000+row.N("duration") > e.Sec())
}
func (e *Engine) MailList(r *storage.Role) ([]*Mail, error) {
	s, err := readMailbox(r)
	if err != nil {
		return nil, err
	}
	list := []*Mail{}
	for _, m := range s.Entries {
		if e.mailActive(m) {
			list = append(list, m)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UID < list[j].UID })
	return list, nil
}

// DeliverMail is internal only. The durable producer key prevents redelivery
// even after a claimed message is deleted; clients cannot supply attachments.
func (e *Engine) DeliverMail(r *storage.Role, key string, tid int64, content string, annexes *Award) (int64, error) {
	row := e.Config.Get("Mail", tid)
	if key == "" || len(key) > 160 || row == nil || len(content) > 32768 {
		return 0, Deny("invalid mail delivery")
	}
	s, err := readMailbox(r)
	if err != nil {
		return 0, err
	}
	if uid := s.Delivered[key]; uid != 0 {
		return uid, nil
	}
	if len(s.Entries) >= 500 || len(s.Delivered) >= 10000 {
		return 0, Deny("mailbox storage limit")
	}
	var award *Award
	if annexes != nil {
		if len(annexes.IDs) != len(annexes.Counts) || len(annexes.IDs) == 0 {
			return 0, Deny("invalid mail attachments")
		}
		award = NewAward()
		for i, id := range annexes.IDs {
			item := e.Config.Get("Item", id)
			mateCard := item != nil && item.N("type") == 27 && item.N("effect") == 0 && e.Config.Get("Mate", id) != nil
			astrologyVoucher := item != nil && (id == 173901 || id == 173902) && item.N("type") == 4 && item.N("effect") == 0
			astrologyStar := item != nil && item.N("type") == 69 && item.N("effect") == 0 && e.Config.Get("Astrology", id) != nil
			figure, _ := e.leaderFigureToken(id)
			sageTitle := e.sageTitleItem(id, item)
			if item == nil || annexes.Counts[i] <= 0 || (item.N("duration_time") != 0 && figure == nil && !sageTitle) || (item.B("only_get_once") && !mateCard && !astrologyVoucher && !astrologyStar && !sageTitle) {
				return 0, Deny("unsupported mail attachment")
			}
			award.IDs = append(award.IDs, id)
			award.Counts = append(award.Counts, annexes.Counts[i])
		}
	}
	s.Sequence++
	s.Entries[s.Sequence] = &Mail{UID: s.Sequence, TID: tid, SendTime: e.Sec() * 1000, Content: content, Annexes: award}
	s.Delivered[key] = s.Sequence
	return s.Sequence, writePrivate(r, "mailbox", s)
}
func (e *Engine) MailAction(r *storage.Role, op string, id int64) (*Award, error) {
	if Get(r, Key(2004, 125)) == 0 {
		return nil, Deny("mail module locked")
	}
	s, err := readMailbox(r)
	if err != nil {
		return nil, err
	}
	if op == "deleteAll" && id != 0 && id != 1 {
		return nil, Deny("invalid mail type")
	}
	if op != "deleteAll" && op != "getAllReward" && !e.mailActive(s.Entries[id]) {
		return nil, Deny("mail missing or expired")
	}
	award := NewAward()
	claim := func(m *Mail) error {
		if m.Rewarded || m.Annexes == nil {
			return nil
		}
		if len(m.Annexes.IDs) != len(m.Annexes.Counts) {
			return Deny("invalid stored attachments")
		}
		for i, item := range m.Annexes.IDs {
			if err := e.Grant(r, award, item, m.Annexes.Counts[i]); err != nil {
				return err
			}
		}
		m.Rewarded = true
		m.Read = true
		return nil
	}
	switch op {
	case "read":
		s.Entries[id].Read = true
	case "getReward":
		if s.Entries[id].Annexes == nil {
			return nil, Deny("mail has no attachments")
		}
		if err := claim(s.Entries[id]); err != nil {
			return nil, err
		}
	case "getAllReward":
		ids := []int64{}
		for uid := range s.Entries {
			ids = append(ids, uid)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, uid := range ids {
			m := s.Entries[uid]
			if e.mailActive(m) {
				if err := claim(m); err != nil {
					return nil, err
				}
			}
		}
	case "delete":
		m := s.Entries[id]
		if m.Annexes != nil && !m.Rewarded {
			return nil, Deny("claim attachments before deleting")
		}
		delete(s.Entries, id)
	case "deleteAll":
		for uid, m := range s.Entries {
			if e.mailActive(m) && e.Config.Get("Mail", m.TID).N("type") == id && ((m.Annexes != nil && m.Rewarded) || (m.Annexes == nil && m.Read)) {
				delete(s.Entries, uid)
			}
		}
	default:
		return nil, Deny("unknown mail action")
	}
	return award, writePrivate(r, "mailbox", s)
}
