package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) CheckBuildGame(r *storage.Role, id int64) (gameconfig.Row, error) {
	row := e.Config.Get("BuildGame", id)
	if row == nil {
		return nil, Deny("unknown building game")
	}
	kind := e.Config.Get("BuildGameType", row.N("type"))
	if kind == nil || Get(r, Key(2004, kind.N("mod"))) == 0 || Get(r, Key(3020, row.N("type"))) == 0 {
		return nil, Deny("building game locked")
	}
	for _, con := range row.A("unlock_con") {
		if err := e.Require(r, con, 0); err != nil {
			return nil, err
		}
	}
	return row, nil
}

// The recovered client reports only tid/win; it supplies no replay to verify.
// A loss never clears an earlier win, and completion never grants rewards.
func (e *Engine) FinishBuildGame(r *storage.Role, id int64, win bool) error {
	if _, err := e.CheckBuildGame(r, id); err != nil {
		return err
	}
	if win {
		r.Set(Key(1318, id), true)
	}
	return nil
}

func (e *Engine) ReceiveBuildGameReward(r *storage.Role, id int64) (*Award, error) {
	row, err := e.CheckBuildGame(r, id)
	if err != nil {
		return nil, err
	}
	if Get(r, Key(1318, id)) == 0 {
		return nil, Deny("building game not finished")
	}
	a := NewAward()
	if Get(r, Key(2318, id)) != 0 {
		return a, nil
	}
	if err := e.achievementAward(r, a, row.A("reward_id"), row.A("reward_count")); err != nil {
		return nil, err
	}
	r.Set(Key(2318, id), true)
	return a, nil
}
