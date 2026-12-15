package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const BudoReportsKey = "budo:reports:864"

// A battle producer writes this private account-bound archive after committing
// its result. The report query never synthesizes a fight or an empty replay.
type BudoReports struct {
	Account string
	RoleID  int64
	Reports []BudoReport
}

type BudoReport struct {
	TargetID       int64  `json:"targetId" msgpack:"targetId"`
	Defend         bool   `json:"defend" msgpack:"defend"`
	Win            bool   `json:"win" msgpack:"win"`
	MyScore        int64  `json:"myScore" msgpack:"myScore"`
	Score          int64  `json:"score" msgpack:"score"`
	EnemyScore     int64  `json:"enemyScore" msgpack:"enemyScore"`
	EnemyLoseScore int64  `json:"enemyLoseScore" msgpack:"enemyLoseScore"`
	Time           int64  `json:"time" msgpack:"time"`
	ReplyID        string `json:"replyId" msgpack:"replyId"`
}

func (e *Engine) BudoReport(actor *storage.Role, activity int64) (any, error) {
	if activity != BudoActivityID || actor.ID <= 0 || actor.Account == "" || Get(actor, Key(2004, 5070)) == 0 {
		return nil, Deny("budo report unavailable")
	}
	out := []BudoReport{}
	if len(actor.Data[BudoReportsKey]) == 0 {
		return map[string]any{"reportMsgList": out}, nil
	}
	p, err := readPrivate[BudoReports](actor, BudoReportsKey)
	if err != nil {
		return nil, err
	}
	if p.Account != actor.Account || p.RoleID != actor.ID {
		return nil, Deny("budo report owner mismatch")
	}
	for _, r := range p.Reports {
		if r.TargetID <= 0 || r.Time <= 0 || r.Time > e.Sec() || r.ReplyID == "" || r.MyScore < 0 || r.EnemyScore < 0 {
			return nil, Deny("invalid authoritative budo report")
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return map[string]any{"reportMsgList": out}, nil
}
