package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

func (e *Engine) FourSeaLocalChatScope(r *storage.Role, wire string) (string, error) {
	if Get(r, Key(2004, 2066)) == 0 || Get(r, 1061) <= 0 {
		return "", Deny("fourSea chat locked")
	}
	begin, end, _ := e.activityPeriod()
	if e.Sec() < begin || e.Sec() >= end {
		return "", Deny("fourSea chat outside period")
	}
	p, err := readPrivate[*fourSeaLocalUser](r, "fourSea:local:866")
	if err != nil {
		return "", err
	}
	if p == nil || p.Begin != begin {
		return "", Deny("enter fourSea before chatting")
	}
	if wire == "3-866" {
		return fmt.Sprintf("\x00chat/fourSea/activity/%d/%d", Get(r, 1061), begin), nil
	}
	// Team operations update 15125 for every affected member in the same
	// transaction; local entry also resets it from the current-period world.
	team := Get(r, 15125)
	if team <= 0 || wire != fmt.Sprintf("1004-866,%d", team) {
		return "", Deny("fourSea team chat forbidden")
	}
	return fmt.Sprintf("\x00chat/fourSea/team/%d/%d/%d", Get(r, 1061), begin, team), nil
}
