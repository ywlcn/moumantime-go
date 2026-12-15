package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const sixCampBroadcastKey = "six-camp:capture-notices"

type SixCampCaptureNotice struct {
	Sequence, Period, Group, Union, Tile               int64
	Activity, TargetUnion, Player, TargetPlayer, Count int64
	Type                                               int
}

// Keep bounded transaction-local history, separate from mutable tile state.
// Readers may settle due battles, but must never replay a settled event.
func appendSixCampNotice(shared *storage.Role, notice SixCampCaptureNotice) error {
	rows, err := readPrivate[[]SixCampCaptureNotice](shared, sixCampBroadcastKey)
	if err != nil {
		return err
	}
	seq := int64(1)
	if len(rows) > 0 {
		seq = rows[len(rows)-1].Sequence + 1
	}
	notice.Sequence = seq
	rows = append(rows, notice)
	if len(rows) > 128 {
		rows = rows[len(rows)-128:]
	}
	return writePrivate(shared, sixCampBroadcastKey, rows)
}

func SixCampBroadcastCursor(shared *storage.Role) (int64, error) {
	rows, err := readPrivate[[]SixCampCaptureNotice](shared, sixCampBroadcastKey)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	return rows[len(rows)-1].Sequence, nil
}

type SixCampBroadcastPush struct {
	World    string
	ViewerID int64
	Notice   SixCampCaptureNotice
}

func (p *SixCampBroadcastPush) SharedAccount() string { return p.World }
func (p *SixCampBroadcastPush) Refresh(shared *storage.Role) (int, any, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return 0, nil, err
	}
	g := u.ForRole(p.ViewerID)
	if g == nil || u.Guilds[p.Notice.Union] == nil {
		return 0, nil, nil
	}
	if p.Notice.Activity == 815 {
		v, er := readPrivate[*SixCampPeakMapState](shared, "six-camp-peak:map")
		if er != nil || v == nil || v.Period != p.Notice.Period {
			return 0, nil, er
		}
		if v.Entered[p.ViewerID].Union != g.ID {
			return 0, nil, nil
		}
	} else if _, variant := SixCampVariant(p.Notice.Activity); variant {
		v, er := readPrivate[*SixCampVariantWorld](shared, sixCampVariantKey(p.Notice.Activity, "world"))
		if er != nil || v == nil || v.Period != p.Notice.Period {
			return 0, nil, er
		}
		viewer := v.Players[p.ViewerID]
		if viewer == nil || !viewer.Entered || viewer.Union != g.ID || viewer.Group != p.Notice.Group {
			return 0, nil, nil
		}
	} else {
		v, err := readPrivate[*SixCampWorld](shared, "six-camp:world")
		if err != nil || v == nil || v.Period != p.Notice.Period {
			return 0, nil, err
		}
		if g == nil || v.Unions[g.ID] == nil || v.Unions[g.ID].Group != p.Notice.Group || v.EnteredUnion[p.ViewerID] != g.ID || u.Guilds[p.Notice.Union] == nil {
			return 0, nil, nil
		}
	}
	kind := p.Notice.Type
	if kind == 0 {
		kind = 3
	} // Existing persisted capture notices.
	displayUnion := p.Notice.Union
	if kind == 3 && g.ID == p.Notice.TargetUnion {
		kind = 4
		displayUnion = p.Notice.TargetUnion
	}
	return 10230005, map[string]any{"broadList": []any{map[string]any{"broadType": kind, "tile": p.Notice.Tile, "unionId": displayUnion, "targetUnionId": p.Notice.TargetUnion, "playerId": p.Notice.Player, "targetPlayerId": p.Notice.TargetPlayer, "count": p.Notice.Count}}}, nil
}

// Enumerate only registered recipients; never scan all stored roles.
func SixCampVariantBroadcastRecipients(shared *storage.Role, activity int64) (map[string]int64, error) {
	v, err := readPrivate[*SixCampVariantWorld](shared, sixCampVariantKey(activity, "world"))
	if err != nil || v == nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for id, player := range v.Players {
		g := u.ForRole(id)
		if player.Entered && g != nil && player.Union == g.ID {
			out[g.Members[id].Account] = id
		}
	}
	return out, nil
}

type sixCampWinLedger struct {
	Period int64
	Counts map[string]int64
}

// A streak belongs to one real army, not to NPC kills or wall damage. Ties
// reset both armies without inventing a winner. The caller owns the transaction.
func sixCampArmyResult(shared *storage.Role, scope SixCampCaptureNotice, attackerKind, defenderKind, attackerLeft, defenderLeft int64) error {
	key := fmt.Sprintf("six-camp:wins:%d", scope.Activity)
	ledger, err := readPrivate[*sixCampWinLedger](shared, key)
	if err != nil {
		return err
	}
	if ledger == nil || ledger.Period != scope.Period {
		ledger = &sixCampWinLedger{Period: scope.Period, Counts: map[string]int64{}}
	}
	armyKey := func(union, player, kind int64) string {
		return fmt.Sprintf("%d:%d:%d:%d", scope.Group, union, player, kind)
	}
	a, b := armyKey(scope.Union, scope.Player, attackerKind), armyKey(scope.TargetUnion, scope.TargetPlayer, defenderKind)
	if attackerLeft == 0 {
		delete(ledger.Counts, a)
	}
	if defenderLeft == 0 {
		delete(ledger.Counts, b)
	}
	if scope.TargetPlayer > 0 && ((attackerLeft > 0 && defenderLeft == 0) || (defenderLeft > 0 && attackerLeft == 0)) {
		winner := a
		if attackerLeft == 0 {
			winner = b
			scope.Player, scope.TargetPlayer = scope.TargetPlayer, scope.Player
			scope.Union, scope.TargetUnion = scope.TargetUnion, scope.Union
		}
		ledger.Counts[winner]++
		scope.Count = ledger.Counts[winner]
		scope.Type = 5
		if err = appendSixCampNotice(shared, scope); err != nil {
			return err
		}
		if scope.Count%5 == 0 {
			scope.Type = 2
			if err = appendSixCampNotice(shared, scope); err != nil {
				return err
			}
		}
	}
	return writePrivate(shared, key, ledger)
}

func SixCampCapturePushes(shared *storage.Role, viewerID, cursor int64, world string) ([]*SixCampBroadcastPush, error) {
	rows, err := readPrivate[[]SixCampCaptureNotice](shared, sixCampBroadcastKey)
	if err != nil {
		return nil, err
	}
	var out []*SixCampBroadcastPush
	for _, row := range rows {
		if row.Sequence <= cursor {
			continue
		}
		p := &SixCampBroadcastPush{World: world, ViewerID: viewerID, Notice: row}
		op, _, err := p.Refresh(shared)
		if err != nil {
			return nil, err
		}
		if op != 0 {
			out = append(out, p)
		}
	}
	return out, nil
}
