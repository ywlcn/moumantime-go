package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampHeroVotes struct {
	Hero       int64   `json:"hero" msgpack:"hero"`
	VoteNum    int64   `json:"voteNum" msgpack:"voteNum"`
	PlayerList []int64 `json:"playerList" msgpack:"playerList"`
}
type SixCampVoteReply struct {
	HeroList     []SixCampHeroVotes `json:"heroList" msgpack:"heroList"`
	MyChooseHero int64              `json:"myChooseHero" msgpack:"myChooseHero"`
}
type SixCampGuildVotes struct {
	Choices  map[int64]int64
	Frozen   bool
	Winner   int64
	Snapshot []SixCampHeroVotes
}
type SixCampVotes struct {
	Period int64
	Guilds map[int64]*SixCampGuildVotes
}

func (e *Engine) sixCampVoteData(shared, actor *storage.Role, guild *UnionData, choice int64) (*SixCampVoteReply, int64, error) {
	start, _, _ := e.activityPeriod()
	state, err := readPrivate[*SixCampVotes](shared, "six-camp:votes")
	if err != nil {
		return nil, 0, err
	}
	if state == nil || state.Period != start {
		state = &SixCampVotes{Period: start, Guilds: map[int64]*SixCampGuildVotes{}}
	}
	if state.Guilds == nil {
		state.Guilds = map[int64]*SixCampGuildVotes{}
	}
	votes := state.Guilds[guild.ID]
	if votes == nil {
		votes = &SixCampGuildVotes{Choices: map[int64]int64{}}
		state.Guilds[guild.ID] = votes
	}
	if votes.Choices == nil {
		votes.Choices = map[int64]int64{}
	}
	heroes := e.Config.Constants.A("SIX_CAMP_HERO_TO_GIANT")
	if len(heroes) != 3 {
		return nil, 0, Deny("six camp original heroes missing")
	}
	if choice > 0 {
		if e.Sec() < start || e.Sec() >= start+3600 || votes.Frozen {
			return nil, 0, Deny("six camp voting closed")
		}
		if choice > int64(len(heroes)) {
			return nil, 0, Deny("six camp unknown hero")
		}
		votes.Choices[actor.ID] = choice
	}
	if !votes.Frozen {
		list := make([]SixCampHeroVotes, len(heroes))
		for i := range list {
			list[i] = SixCampHeroVotes{Hero: int64(i + 1), PlayerList: []int64{}}
		}
		for player, hero := range votes.Choices {
			if _, ok := guild.Members[player]; !ok {
				delete(votes.Choices, player)
				continue
			}
			if hero < 1 || hero > int64(len(list)) {
				return nil, 0, Deny("six camp saved hero invalid")
			}
			row := &list[hero-1]
			row.PlayerList = append(row.PlayerList, player)
			row.VoteNum++
		}
		winner := int64(1)
		for i := range list {
			sort.Slice(list[i].PlayerList, func(a, b int) bool { return list[i].PlayerList[a] < list[i].PlayerList[b] })
			if list[i].VoteNum > list[winner-1].VoteNum {
				winner = list[i].Hero
			}
		}
		votes.Snapshot = list
		votes.Winner = winner
		// Local weekly signup is the first hour from the published period config.
		// Majority wins; ties/no votes choose original hero 1. Freeze on first
		// authoritative request after signup, retaining actual voter identities.
		votes.Frozen = e.Sec() >= start+3600
	}
	if err = writePrivate(shared, "six-camp:votes", state); err != nil {
		return nil, 0, err
	}
	return &SixCampVoteReply{HeroList: votes.Snapshot, MyChooseHero: votes.Choices[actor.ID]}, votes.Winner, nil
}

func (e *Engine) SixCampVote(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp voting locked")
	}
	_, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("six camp real union required")
	}
	choice := int64(0)
	switch op {
	case "postVote":
		choice = args.N("chooseHero")
		if choice < 1 || choice > 3 {
			return nil, Deny("six camp invalid hero")
		}
	case "getVoteInfo":
	default:
		return nil, Deny("unknown six camp vote request")
	}
	reply, _, err := e.sixCampVoteData(shared, actor, g, choice)
	return reply, err
}
