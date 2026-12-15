package gameplay

import "shiguang/pkg/storage"

// Original WithYouDt flags 731/219/91 include dirtyDt bit64. Total score
// flags24 do not; never accept it as a client-controlled objective source.
func (e *Engine) WithYouUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 838); err != nil {
		return err
	}
	base, index := id%100000, id/100000
	switch base {
	case 5144, 6144:
		if index != 838 || value < 0 || value > 1 || (value == 1 && Get(r, Key(7144, 838)) < 10) {
			return Deny("with-you preference locked")
		}
	case 8144:
		if index != 838 || value < 1 || value > 7 {
			return Deny("unknown with-you spot")
		}
	case 9144:
		if index != 0 || (value != 0 && value != 838) {
			return Deny("invalid with-you invite acknowledgement")
		}
	default:
		return Deny("with-you preference not writable")
	}
	r.Set(id, value)
	return nil
}
