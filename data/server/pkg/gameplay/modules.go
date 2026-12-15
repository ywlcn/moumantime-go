package gameplay

import "shiguang/pkg/storage"

// LocalServerOpenDayTarget is the private-server open-day calendar.
// Config scan (excluding never-sentinels like 999999): Mod max 167, Book
// unlockDay max 384, Treasure 60, Shop 70. Target = max + 1 so every real
// day gate is already satisfied after login.
const LocalServerOpenDayTarget int64 = 385

// LocalServerOpenTime returns UTC seconds for SERVER_OPEN_TIME (3061) so that
// ServerOpenDay equals LocalServerOpenDayTarget at now (UTC+8 midnights).
func LocalServerOpenTime(now int64) int64 {
	if now <= 0 {
		return 0
	}
	today := (now + 28800) / 86400
	startDay := today - (LocalServerOpenDayTarget - 1)
	return startDay*86400 - 28800
}

// EnsureLocalServerOpenDay rewrites 3061 when the role is behind the private
// target calendar (or missing open time entirely).
func (e *Engine) EnsureLocalServerOpenDay(r *storage.Role) {
	now := e.Sec()
	want := LocalServerOpenTime(now)
	if want <= 0 {
		return
	}
	if Get(r, 3061) == 0 || e.ServerOpenDay(r) < LocalServerOpenDayTarget {
		r.Set(3061, want)
	}
}

// The local bootstrap persists SERVER_OPEN_TIME (3061) in seconds. Use the
// same UTC+8 calendar boundaries as the client, rather than elapsed 24h blocks.
func (e *Engine) ServerOpenDay(r *storage.Role) int64 {
	start := Get(r, 3061)
	if start <= 0 || start > e.Sec() {
		return 0
	}
	return (e.Sec()+28800)/86400 - (start+28800)/86400 + 1
}

// Matches client User.getServerRound (cfg556 game.js 8385010).
// Older local saves have no channel round length; first-round queries remain
// well-defined, but later rounds must not guess that missing channel setting.
func (e *Engine) ServerRound(r *storage.Role) (int64, error) {
	day, first, later := e.ServerOpenDay(r), Get(r, 16061), Get(r, 17061)
	if day <= 0 || first <= 0 {
		return 0, Deny("server round calendar unavailable")
	}
	if day <= first {
		return 1, nil
	}
	if later <= 0 {
		return 0, Deny("channel round length unavailable")
	}
	return (day-first)/later + 2, nil
}

func (e *Engine) moduleDayReady(r *storage.Role, id int64) bool {
	row := e.Config.Get("Mod", id)
	if row == nil {
		return false
	}
	need := row.N("open_day")
	if need == 0 {
		return true
	}
	day := e.ServerOpenDay(r)
	if day >= need {
		return true
	}
	// Preserve the existing local early-access policy for these four modules.
	if id == 114 || id == 5030 || id == 902 || id == 149 {
		return true
	}
	// Private local servers often sit on open-day 1 while players already meet
	// age/mission unlock_con (mate arts, private house, funds, etc.). Official
	// schedules open most lifestyle modules within the first month — honor
	// unlock_con once the server calendar has started.
	return day > 0 && need <= 30
}

func (e *Engine) UnlockModule(r *storage.Role, id int64) error {
	row := e.Config.Get("Mod", id)
	if row == nil {
		return Deny("unknown module")
	}
	if Get(r, Key(2004, id)) > 0 {
		return nil // Client unlock notifications can race the normal reconciliation.
	}
	if !e.moduleDayReady(r, id) {
		return Deny("module server day requirement")
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return err
	}
	r.Set(Key(2004, id), 1)
	r.Set(Key(4004, id), e.Sec())
	return nil
}
