package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

func (e *Engine) JoyLifeSkyChatScope(actor *storage.Role, wire string) (string, error) {
	if Get(actor, Key(2004, 5150)) == 0 || Get(actor, 1061) <= 0 {
		return "", Deny("joy life chat locked")
	}
	start, _, show := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= show {
		return "", Deny("joy life chat outside period")
	}
	p, err := readPrivate[*JoyLifeCivilization](actor, joyCivilKey(817))
	if err != nil {
		return "", err
	}
	if p == nil || p.Period != start || p.ActivityID != 817 || p.Kind != 274 {
		return "", Deny("enter joy life before chatting")
	}
	selected, er := readPrivate[int64](actor, "joy-life:civilization:selected")
	if er != nil {
		return "", er
	}
	if selected != 817 || Get(actor, 16180) != 817 {
		return "", Deny("civilization not current")
	}
	if wire == "3-817" {
		return fmt.Sprintf("\x00chat/joy-sky/817/activity/%d/%d", Get(actor, 1061), start), nil
	}
	sect := p.SectID
	if sect == 0 {
		sect = actor.ID%4 + 301
	}
	if sect < 301 || sect > 304 || wire != fmt.Sprintf("1004-%d,%d", JoyLifeCivilizationAgainActivityID, sect) {
		return "", Deny("joy life faction chat forbidden")
	}
	return fmt.Sprintf("\x00chat/joy-sky/817/%d/%d/%d", Get(actor, 1061), start, sect), nil
}
