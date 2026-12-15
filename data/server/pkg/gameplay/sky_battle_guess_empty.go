package gameplay

import "shiguang/pkg/storage"

// A genuine absence of this period's points rooms is a valid empty read, only
// after qualification opens and only when no current ballot/final state exists.
// Decode failures and inconsistent saved state must take the normal error path.
func (e *Engine) skyBattleEmptyGuessRead(world, actor *storage.Role, period int64) (bool, error) {
	if e.Sec() < period+4*86400 {
		return false, nil
	}
	rooms, err := readPrivate[*SkyBattleRoomBook](world, skyBattleRoomKey)
	if err != nil {
		return false, err
	}
	if rooms != nil && rooms.Period == period && len(rooms.Rooms) > 0 {
		return false, nil
	}
	saved, err := readPrivate[*SkyBattleGuessState](actor, skyBattleGuessKey)
	if err != nil {
		return false, err
	}
	if saved != nil && saved.Period == period && (len(saved.Teams) > 0 || saved.Claimed) {
		return false, nil
	}
	votes, err := readPrivate[*skyBattleGuessBook](world, "sky-battle:guess-counts:v1")
	if err != nil {
		return false, err
	}
	if votes != nil && votes.Period == period && len(votes.Picks) > 0 {
		return false, nil
	}
	q, err := readPrivate[*SkyBattleQualification](world, skyBattleQualificationKey)
	if err != nil {
		return false, err
	}
	if q != nil && q.Period == period {
		return false, nil
	}
	finals, err := readPrivate[*SkyBattleRoomBook](world, skyBattleFinalRoomKey)
	if err != nil {
		return false, err
	}
	if finals != nil && finals.Period == period {
		return false, nil
	}
	settled, err := readPrivate[*SkyBattleSettlement](world, skyBattleFinalSettlementKey)
	if err != nil {
		return false, err
	}
	if settled != nil && settled.Period == period {
		return false, nil
	}
	return true, nil
}
