package gameplay

import "shiguang/pkg/storage"

func (e *Engine) yanFireRecruitRate(p *YanFirePlayer) int64 {
	level := max(int64(1), p.Level)
	return 100 * (1000 + e.Config.Get("YanFireOffcierLv", level).N("recruit_add")) / 1000
}

// The original map floors movement speed before dividing path distance.
// Local detail uses base speed 1 and edge distance 1. Grades 1..4 therefore
// still move at integer speed 1. Original refreshBuff adds move_add to buff4,
// while getTeamMoveSpeed adds that buff and the grade value separately.
func (e *Engine) yanFireMoveDuration(p *YanFirePlayer, edges int64) int64 {
	level := max(int64(1), p.Level)
	speed := max(int64(1), (1000+2*e.Config.Get("YanFireOffcierLv", level).N("move_add"))/1000)
	return max(int64(1), (edges*1000+speed-1)/speed)
}
func (e *Engine) YanFireLevelUp(shared, actor *storage.Role, id int64) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return nil, err
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return nil, err
	}
	p := b.Players[actor.Account]
	if e.Sec() < b.Period+34*3600 || e.Sec() >= b.Period+106*3600 || p == nil || p.Entered == 0 || p.Level >= 5 {
		return nil, Deny("officer upgrade unavailable")
	}
	next := e.Config.Get("YanFireOffcierLv", p.Level+1)
	if next == nil || yanFireCombat(b).Scores[p.ID] < next.N("need_score") {
		return nil, Deny("insufficient actual battle merit")
	}
	if required := next.N("need_rank"); required > 0 {
		rank := yanFireOfficerRank(b, p)
		if rank <= 0 || rank > required {
			return nil, Deny("officer rank requirement not met")
		}
	}
	p.Level++
	for _, team := range p.Teams {
		team.Level = p.Level
	}
	e.yanFireOfficerBuff(actor, p)
	e.yanFireBattleProject(actor, p)
	if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	return map[string]any{"level": p.Level}, nil
}

func yanFireOfficerRank(b *YanFireBattle, p *YanFirePlayer) int64 {
	score := yanFireCombat(b).Scores[p.ID]
	if score <= 0 {
		return 0
	}
	rank := int64(1)
	for _, other := range b.Players {
		n := yanFireCombat(b).Scores[other.ID]
		if other.Camp == p.Camp && (n > score || n == score && other.ID < p.ID) {
			rank++
		}
	}
	return rank
}
func (e *Engine) yanFireOfficerCheck(b *YanFireBattle, p *YanFirePlayer) {
	row := e.Config.Get("YanFireOffcierLv", 5)
	rank := yanFireOfficerRank(b, p)
	if p.Level == 5 && (yanFireCombat(b).Scores[p.ID] < row.N("need_score") || rank <= 0 || rank > row.N("need_rank")) {
		p.Level = 4
		for _, team := range p.Teams {
			team.Level = 4
		}
	}
}

func (e *Engine) yanFireOfficerBuff(actor *storage.Role, p *YanFirePlayer) {
	actor.Set(Key(73195, 4), e.Config.Get("YanFireOffcierLv", p.Level).N("move_add"))
}
