package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// The caller commits offices, notices and affected roles in one transaction.
func (e *Engine) JoyLifeGovernanceWithNotice(world, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []string, []string, []JoyLifePVPEvent, error) {
	governance, command, book, clock, key := e.joyGovernance, e.JoyLifeGovernanceCommand, e.joyPVPBook, e.joyPVPClock, joyPVPKey
	switch args.N("activityId") {
	case 814:
	case 816:
		governance, command, book, clock, key = e.joyCivilGovernance, e.JoyLifeCivilGovernanceCommand, e.joyCivilPVPBook, e.joyCivilPVPClock, joyCivilPVPKey
	case 817:
		governance, command, book, clock, key = e.joySkyGovernance, e.JoyLifeSkyGovernanceCommand, e.joySkyPVPBook, e.joySkyPVPClock, joySkyPVPKey
	default:
		return nil, nil, nil, nil, Deny("unsupported governance activity")
	}
	server := Get(actor, 1061)
	before, err := governance(world, server)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	out, changed, notify, err := command(world, actor, roles, op, args)
	if err != nil || (op != "appointMinorUser" && op != "markPlace") {
		return out, changed, notify, nil, err
	}
	view := out.(map[string]any)["camp"].(map[string]any)
	camp := gameconfig.Number(view["campId"])
	old := before.Camps[camp]
	if old == nil {
		old = &JoyLifeCampOffice{}
	}
	b, err := book(world, server)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	round, _, _, _ := clock()
	r := b.Rounds[round]
	if r == nil {
		r = &JoyLifePVPRound{Round: round, Members: map[int64]*JoyLifePVPParticipant{}}
		b.Rounds[round] = r
	}
	cursor := r.NoticeSequence
	user := func(id int64) map[string]any {
		for _, role := range roles {
			if role.ID == id && Get(role, 1061) == server {
				return map[string]any{"userId": id, "nickName": role.Attributes["7001"], "serverId": server, "decoration": Get(role, 4003)}
			}
		}
		return nil
	}
	now := e.joyLifeNowMS()
	if op == "appointMinorUser" {
		if old.MinorID != 0 && old.LeaderID == actor.ID {
			if target := user(old.MinorID); target != nil {
				joyPVPAppendNotice(r, now, 9, camp, "", user(actor.ID), target)
			}
		}
		if target := user(args.N("minorUserId")); args.N("minorUserId") != 0 && target != nil {
			joyPVPAppendNotice(r, now, 8, camp, "", user(actor.ID), target)
		}
	} else {
		major, _ := view["majorUser"].(map[string]any)
		leader := gameconfig.Number(major["userId"])
		kind, previous := int64(11), old.MinorPlace
		if leader == actor.ID {
			kind, previous = 10, old.MajorPlace
		}
		if old.LeaderID != leader || (kind == 11 && old.MinorID != actor.ID) {
			previous = 0 // A changed office resets its old marker in the command.
		}
		if previous != args.N("placeId") {
			joyPVPAppendNotice(r, now, kind, camp, fmt.Sprint(args.N("placeId")), user(actor.ID), nil)
		}
	}
	events := joyPVPNoticeEvents(r, b.Period, cursor)
	for i := range events {
		for account, role := range roles {
			p := r.Members[role.ID]
			if Get(role, 1061) == server && joyPVPVisible(p, now) && (events[i].Camp == 0 || events[i].Camp == p.Camp) {
				events[i].Accounts = append(events[i].Accounts, account)
			}
		}
		sort.Strings(events[i].Accounts)
	}
	if err = writePrivate(world, key(server), b); err != nil {
		return nil, nil, nil, nil, err
	}
	return out, changed, notify, events, nil
}
