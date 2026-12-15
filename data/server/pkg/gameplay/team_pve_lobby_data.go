package gameplay

import (
	"errors"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const TeamPveLobbyKey = "teamPve:lobby"

var ErrTeamPveParticipants = errors.New("team pve participants changed")

type TeamPveGiant struct {
	PlayerID   int64 `json:"playerId" msgpack:"playerId"`
	Tid        int64 `json:"tid" msgpack:"tid"`
	Level      int64 `json:"level" msgpack:"level"`
	Star       int64 `json:"star" msgpack:"star"`
	SkinTid    int64 `json:"skinTid" msgpack:"skinTid"`
	HP         int64 `json:"hp" msgpack:"hp"`
	Atk        int64 `json:"atk" msgpack:"atk"`
	Power      int64 `json:"power" msgpack:"power"`
	Armour     int64 `json:"armour" msgpack:"armour"`
	FirePower  int64 `json:"firePower" msgpack:"firePower"`
	Leadership int64 `json:"leadership" msgpack:"leadership"`
}
type TeamPvePet struct {
	PlayerID int64 `json:"playerId" msgpack:"playerId"`
	PetTid   int64 `json:"petTid" msgpack:"petTid"`
	Level    int64 `json:"level" msgpack:"level"`
	Star     int64 `json:"star" msgpack:"star"`
	EvolveLv int64 `json:"evolveLv" msgpack:"evolveLv"`
	RiseLv   int64 `json:"riseLv" msgpack:"riseLv"`
}
type TeamPvePloy struct {
	PlayerID int64 `json:"playerId" msgpack:"playerId"`
	PloyTid  int64 `json:"ployTid" msgpack:"ployTid"`
	Level    int64 `json:"level" msgpack:"level"`
}
type TeamPveFightTeam struct {
	Power     int64          `json:"power" msgpack:"power"`
	GiantList []TeamPveGiant `json:"giantList" msgpack:"giantList"`
	PetList   []TeamPvePet   `json:"petList" msgpack:"petList"`
	PloyList  []TeamPvePloy  `json:"ployList" msgpack:"ployList"`
	CarTid    int64          `json:"carTid" msgpack:"carTid"`
}
type TeamPveMember struct {
	PlayerID       int64            `json:"playerId" msgpack:"playerId"`
	ServerID       int64            `json:"serverId" msgpack:"serverId"`
	State          int64            `json:"state" msgpack:"state"`
	Power          int64            `json:"power" msgpack:"power"`
	Storey         int64            `json:"storey" msgpack:"storey"`
	ChallengeCount int64            `json:"challengeCount" msgpack:"challengeCount"`
	FightTeam      TeamPveFightTeam `json:"fightTeam" msgpack:"fightTeam"`
}

// World is server-local metadata used to rebuild delayed notifications from
// current committed storage. It is never included in the original wire schema.
type TeamPveLobbyPush struct {
	World    string       `json:"-" msgpack:"-"`
	Team     *TeamPveTeam `json:"team" msgpack:"team"`
	SyncType int64        `json:"syncType" msgpack:"syncType"`
}
type TeamPveTeam struct {
	BuffOptions []int64           `json:"buffOptions,omitempty" msgpack:"buffOptions,omitempty"`
	TeamID      int64             `json:"teamId" msgpack:"teamId"`
	TeamName    string            `json:"teamName" msgpack:"teamName"`
	Captain     int64             `json:"captain" msgpack:"captain"`
	Difficulty  int64             `json:"difficulty" msgpack:"difficulty"`
	ServerID    int64             `json:"serverId" msgpack:"serverId"`
	TeamState   int64             `json:"teamState" msgpack:"teamState"`
	Storey      int64             `json:"storey" msgpack:"storey"`
	LoseCount   int64             `json:"loseCount" msgpack:"loseCount"`
	OpTime      int64             `json:"opTime" msgpack:"opTime"`
	HasApplied  bool              `json:"hasApplied" msgpack:"hasApplied"`
	Teammate    []TeamPveMember   `json:"teammate" msgpack:"teammate"`
	FightTeam   *TeamPveFightTeam `json:"fightTeam" msgpack:"fightTeam"`
}
type TeamPveApplication struct {
	PlayerID    int64 `json:"playerId" msgpack:"playerId"`
	Power       int64 `json:"power" msgpack:"power"`
	AppliedTime int64 `json:"appliedTime" msgpack:"appliedTime"`
}
type teamPveRecord struct {
	Combat            *teamPveCombatState          `json:"combat,omitempty"`
	Team              TeamPveTeam                  `json:"team"`
	Accounts          map[int64]string             `json:"accounts"`
	Applications      map[int64]TeamPveApplication `json:"applications"`
	ApplicantAccounts map[int64]string             `json:"applicantAccounts"`
}
type teamPveLobby struct {
	Scores     map[string]teamPveScore   `json:"scores,omitempty"`
	Finals     map[string][]teamPveScore `json:"finals,omitempty"`
	Week       int64                     `json:"week"`
	NextID     int64                     `json:"nextId"`
	Teams      map[int64]*teamPveRecord  `json:"teams"`
	Membership map[int64]int64           `json:"membership"`
}

func (e *Engine) teamPveWeek() (int64, int64) {
	week, _, _ := e.activityPeriod()
	times := e.Config.Constants.A("TEAM_PVE_TIME")
	if len(times) != 2 {
		return week, 0
	}
	if e.Sec() < week+3600*gameconfig.Number(times[0]) {
		return week, 0
	}
	if e.Sec() <= week+3600*gameconfig.Number(times[1]) {
		return week, 1
	}
	return week, 2
}
func (e *Engine) teamPveRead(shared *storage.Role) (teamPveLobby, error) {
	l, err := readPrivate[teamPveLobby](shared, TeamPveLobbyKey)
	if err != nil {
		return l, err
	}
	week, _ := e.teamPveWeek()
	if l.Week != week {
		l = teamPveLobby{Week: week, NextID: l.NextID}
	}
	if l.Teams == nil {
		l.Teams = map[int64]*teamPveRecord{}
	}
	if l.Membership == nil {
		l.Membership = map[int64]int64{}
	}
	return l, nil
}
func (e *Engine) TeamPveDaily(r *storage.Role) {
	if Get(r, Key(2004, 6015)) == 0 {
		return
	}
	week, stage := e.teamPveWeek()
	if state(r)["teamPve:week"] != week {
		state(r)["teamPve:week"] = week
		for _, row := range e.Config.Tables["TeamPve"] {
			r.Set(Key(9301, row.N("level")), 0)
			r.Set(Key(10301, row.N("level")), 0)
		}
		for _, row := range e.Config.Tables["TeamPveBox"] {
			r.Set(Key(12301, row.N("tid")), 0)
		}
		for _, key := range []int64{1301, 2301, 4301, 6301, 13301, 22301, 23301, 24301} {
			r.Set(key, 0)
		}
		// Local same-server grouping. Difficulty is frozen on first observation
		// of this week; no original cross-server grouping/private thresholds claimed.
		age := e.Config.Get("Leader", Get(r, 5001)).N("leader_age")
		difficulty := int64(0)
		for _, row := range e.Config.Tables["TeamPveDifficulty"] {
			if age >= row.N("age") {
				difficulty = max(difficulty, row.N("tid"))
			}
		}
		r.Set(3301, difficulty)
		r.Set(15301, difficulty)
		r.Set(14301, week)
	}
	r.Set(5301, stage)
	r.Set(16301, Get(r, 3301) > 0)
	r.Set(25301, Get(r, 3301) > 0)
	for _, row := range e.Config.Tables["TeamPveDifficulty"] {
		r.Set(Key(17301, row.N("tid")), row.N("tid") <= Get(r, 3301))
	}
}
func (e *Engine) TeamPveParticipants(shared, actor *storage.Role, teamID int64) ([]string, error) {
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	accounts := map[string]bool{}
	for _, id := range []int64{teamID, l.Membership[actor.ID]} {
		if team := l.Teams[id]; team != nil {
			for _, a := range team.Accounts {
				accounts[a] = true
			}
			for _, a := range team.ApplicantAccounts {
				accounts[a] = true
			}
		}
	}
	list := []string{}
	for a := range accounts {
		if a != "" {
			list = append(list, a)
		}
	}
	sort.Strings(list)
	return list, nil
}
