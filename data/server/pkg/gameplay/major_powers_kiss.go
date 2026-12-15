package gameplay

import "shiguang/pkg/storage"

const majorKissKey = "major-powers:kiss:v1"

type majorKissReceipt struct {
	Version int
	Week    int64
}

// Local reset boundary follows the existing server calendar: Monday UTC+8.
func (e *Engine) majorKissWeek() int64 { return ((e.Sec()+28800)/86400 + 3) / 7 }

func (e *Engine) MajorKissProject(r *storage.Role) error {
	p, err := readPrivate[*majorKissReceipt](r, majorKissKey)
	if err != nil {
		return err
	}
	if p == nil && Get(r, 6158) > 0 {
		// Preserve an older already-claimed flag when first introducing receipts.
		p = &majorKissReceipt{Version: 1, Week: e.majorKissWeek()}
		if err = writePrivate(r, majorKissKey, p); err != nil {
			return err
		}
	}
	if p != nil && p.Version != 1 {
		return Deny("unsupported major kiss receipt")
	}
	claimed := p != nil && p.Week >= e.majorKissWeek()
	if p != nil || Get(r, Key(2004, 5888)) > 0 {
		r.Set(6158, claimed)
	}
	return nil
}

func (e *Engine) majorKiss(r *storage.Role, board *MajorBoard) (any, error) {
	if err := e.MajorKissProject(r); err != nil {
		return nil, err
	}
	if Get(r, 6158) != 0 {
		return nil, Deny("major weekly upvote already claimed")
	}
	occupied := false
	for _, seat := range board.Seats {
		occupied = occupied || seat.Occupier > 0
	}
	if !occupied {
		return nil, Deny("major powers has no occupied seats")
	}
	item, count := e.Config.Constants.N("MAJOR_PLAYER_KISS_REWARD"), e.Config.Constants.N("MAJOR_PLAYER_KISS_REWARD_NUM")
	if item <= 0 || count <= 0 {
		return nil, Deny("major kiss reward configuration missing")
	}
	a := NewAward()
	if err := e.Grant(r, a, item, count); err != nil {
		return nil, err
	}
	if err := writePrivate(r, majorKissKey, &majorKissReceipt{Version: 1, Week: e.majorKissWeek()}); err != nil {
		return nil, err
	}
	r.Set(6158, true)
	return map[string]any{"awardData": a}, nil
}
