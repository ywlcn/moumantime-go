package gameplay

import "shiguang/pkg/storage"

// LycheePosterAck accepts only the native module's display-only remember day.
// The account endpoint advertises UTC+8; native secToDayIndex is one-based.
func (e *Engine) LycheePosterAck(actor *storage.Role, id, day int64) error {
	today := (e.Sec()+8*3600)/86400 + 1
	if id != Key(9063, 6140) || Get(actor, Key(2004, 6140)) == 0 || day < today-1 || day > today || day <= 0 {
		return Deny("invalid lychee poster acknowledgement")
	}
	// Yesterday is allowed for a response crossing midnight, but never rewinds
	// an already acknowledged current day or writes a future suppression date.
	actor.Set(id, max(day, min(today, Get(actor, id))))
	return nil
}
