package gameplay

import "shiguang/pkg/storage"

// Local rule: player-wide consecutive PVP victories, milestones every five.
// Stored with the actual casualty/retreat transaction, never called for NPCs.
type warKillStreak struct {
	World                           string
	Round, Start, Map, Union, Count int64
}

type WarKillNotice struct {
	PlayerID    int64 `json:"playerId" msgpack:"playerId"`
	DiePlayerID int64 `json:"diePlayerId" msgpack:"diePlayerId"`
	UnionID     int64 `json:"unionId" msgpack:"unionId"`
	DieUnionID  int64 `json:"dieUnionId" msgpack:"dieUnionId"`
	Count       int64 `json:"count" msgpack:"count"`
	ShutDown    bool  `json:"shutDown" msgpack:"shutDown"`
}

type WarKillEvent struct {
	Sequence, Round, Start, Map int64
	Notice                      WarKillNotice
}

type warKillBook struct {
	Sequence int64
	Events   []WarKillEvent
}

func warKillScope(world string, r *storage.Role) warKillStreak {
	return warKillStreak{World: world, Round: Get(r, 63041), Start: Get(r, 36041), Map: Get(r, 71041), Union: Get(r, 1052)}
}

func warReadKillStreak(world string, r *storage.Role) (warKillStreak, error) {
	v, err := readPrivate[warKillStreak](r, "war:kill-streak:v1")
	want := warKillScope(world, r)
	count := v.Count
	v.Count = 0
	if v != want {
		return want, err
	}
	v.Count = count
	return v, err
}

func warRecordPlayerVictory(shared, winner, loser *storage.Role) error {
	if winner == nil || loser == nil || winner.ID == loser.ID {
		return Deny("invalid war player victory")
	}
	w, err := warReadKillStreak(shared.Account, winner)
	if err != nil {
		return err
	}
	l, err := warReadKillStreak(shared.Account, loser)
	if err != nil {
		return err
	}
	if w.Round != l.Round || w.Start != l.Start || w.Map != l.Map || w.Union <= 0 || l.Union <= 0 || w.Union == l.Union {
		return Deny("war player victory scope mismatch")
	}
	w.Count++
	book, err := readPrivate[warKillBook](shared, "war:kill-notices:v1")
	if err != nil {
		return err
	}
	appendNotice := func(count int64, shutdown bool) {
		book.Sequence++
		book.Events = append(book.Events, WarKillEvent{Sequence: book.Sequence, Round: w.Round, Start: w.Start, Map: w.Map,
			Notice: WarKillNotice{PlayerID: winner.ID, DiePlayerID: loser.ID, UnionID: w.Union, DieUnionID: l.Union, Count: count, ShutDown: shutdown}})
	}
	if l.Count >= 5 {
		appendNotice(l.Count, true)
	}
	if w.Count%5 == 0 {
		appendNotice(w.Count, false)
	}
	l.Count = 0
	if len(book.Events) > 128 {
		book.Events = book.Events[len(book.Events)-128:]
	}
	if err = writePrivate(winner, "war:kill-streak:v1", w); err != nil {
		return err
	}
	if err = writePrivate(loser, "war:kill-streak:v1", l); err != nil {
		return err
	}
	return writePrivate(shared, "war:kill-notices:v1", book)
}

func WarKillCursor(shared *storage.Role) (int64, error) {
	b, err := readPrivate[warKillBook](shared, "war:kill-notices:v1")
	return b.Sequence, err
}

func WarKillEventsAfter(shared *storage.Role, cursor int64) ([]WarKillEvent, error) {
	b, err := readPrivate[warKillBook](shared, "war:kill-notices:v1")
	out := []WarKillEvent{}
	for _, v := range b.Events {
		if v.Sequence > cursor {
			out = append(out, v)
		}
	}
	return out, err
}

// Refresh uses the recipient role, so a queued notice cannot cross a map,
// world, round or guild change. The event still carries both historical guilds.
type WarKillPush struct {
	Account, World string
	Union          int64
	Events         []WarKillEvent
}

func (p *WarKillPush) SharedAccount() string { return p.Account }
func (p *WarKillPush) Refresh(r *storage.Role) (int, any, error) {
	clock, err := readPrivate[WarWorldClock](r, "war:world-clock")
	if err != nil {
		return 0, nil, err
	}
	if r.Account != p.Account || clock.World != p.World || p.Union <= 0 || Get(r, 1052) != p.Union {
		return 0, nil, nil
	}
	out := []WarKillNotice{}
	for _, v := range p.Events {
		if v.Round == Get(r, 63041) && v.Start == Get(r, 36041) && v.Map == Get(r, 71041) {
			out = append(out, v.Notice)
		}
	}
	if len(out) == 0 {
		return 0, nil, nil
	}
	return 80090112, out, nil
}
