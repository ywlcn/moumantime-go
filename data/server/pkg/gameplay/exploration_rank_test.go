package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"testing"
	"time"
)

func TestExplorationRankAuthoritativeFreezeAndAliases(t *testing.T) {
	for _, id := range []int64{863, 867} {
		t.Run(strconv.FormatInt(id, 10), func(t *testing.T) {
			e := ployTestEngine(t)
			now := int64(1800000000)
			e.Now = func() time.Time { return time.Unix(now, 0) }
			begin, end, _ := e.activityPeriod()
			now = begin + 10
			actor := &storage.Role{ID: 12, Account: "explorer", Attributes: map[string]any{}}
			actor.Set(1061, 1)
			actor.Set(Key(2004, 5037), 1)
			actor.Set(Key(2004, 8030), 1)
			world := &storage.Role{Attributes: map[string]any{}}
			unions := &storage.Role{Attributes: map[string]any{}}
			personal, group := int64(1), int64(2)
			if id == 863 {
				if err := writePrivate(world, fiveHillArenaKey, FiveHillArena{Begin: begin, Players: map[int64]*FiveHillArenaPlayer{12: {ID: 12, Account: actor.Account, Score: 100, TeamID: 20}, 13: {ID: 13, Account: "peer", Score: 200, TeamID: 20}}}); err != nil {
					t.Fatal(err)
				}
				if err := writePrivate(world, FiveHillSocialKey, FiveHillSocial{Begin: begin, Members: map[int64]FiveHillSocialMember{12: {Account: actor.Account, Team: 20}, 13: {Account: "peer", Team: 20}}}); err != nil {
					t.Fatal(err)
				}
				if err := writePrivate(unions, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{10: {ID: 10, Name: "真实联盟", Leader: 12, Flag: 1, Members: map[int64]UnionMember{12: {ID: 12, Account: actor.Account}}}}}); err != nil {
					t.Fatal(err)
				}
			} else {
				personal, group = 2802, 2801
				if err := writePrivate(world, TeamWestLandWorldKey, TeamWestLandExploreState{Begin: begin, Users: map[int64]*TeamWestLandUser{12: {Account: actor.Account, Team: 20, Name: "探索者", Score: 100}, 13: {Account: "peer", Team: 20, Name: "队友", Score: 200}}, Teams: map[int64]*TeamWestLandExploreTeam{20: {Number: 20, Name: "西行", TotalScore: 300, Members: map[int64]string{12: actor.Account, 13: "peer"}, Chapters: map[int64]*TeamWestLandChapter{1: {ID: 1, Points: map[int64]gameconfig.Row{1: {"status": int64(4)}}}}}}}); err != nil {
					t.Fatal(err)
				}
			}
			for _, tid := range []int64{personal, group} {
				out, err := e.ExplorationRank(world, unions, actor, id, tid, "list", nil)
				if err != nil {
					t.Fatal(err)
				}
				msg := out.(*ActivityRankListResult).RankMsg
				if file := os.Getenv("SHIGUANG_WEST_RANK_FIXTURE"); file != "" && id == 867 && tid == group {
					b, _ := json.Marshal(out)
					if err = os.WriteFile(file, b, 0600); err != nil {
						t.Fatal(err)
					}
				}
				var rows struct{ RankInfo []map[string]any }
				if err = json.Unmarshal([]byte(msg.RankList), &rows); err != nil {
					t.Fatal(err)
				}
				want := int64(2)
				if tid == group {
					want = 1
				}
				if len(rows.RankInfo) != 30 || msg.MyRank != want {
					t.Fatalf("bad rank: %+v", msg)
				}
				if _, err = e.ExplorationRank(world, unions, actor, id, tid, "getCommonRankReward", nil); !IsRefusal(err) {
					t.Fatal("early reward", err)
				}
			}
			if id == 863 {
				out, err := e.ExplorationRank(world, unions, actor, id, 5, "list", nil)
				if err != nil {
					t.Fatal(err)
				}
				var rows struct{ RankInfo []any }
				_ = json.Unmarshal([]byte(out.(*ActivityRankListResult).RankMsg.RankList), &rows)
				if len(rows.RankInfo) != 2 {
					t.Fatal("member board includes display NPC")
				}
			}
			now = end + 1
			for _, tid := range []int64{personal, group} {
				if _, err := e.ExplorationRank(world, unions, actor, id, tid, "getCommonRankReward", nil); err != nil {
					t.Fatal(err)
				}
			}
			if Get(actor, Key(13005, 101000)) != 160 {
				t.Fatal("expected real rank 2 and team rank 1 rewards", Get(actor, Key(13005, 101000)))
			}
			if id == 863 {
				entry, settled, err := e.FiveHillSettledRankEntry(world, unions, actor)
				if err != nil || !settled || entry.(map[string]any)["rank"] != int64(2) || entry.(map[string]any)["rankPersonRewardTime"] != end {
					t.Fatal("claim-window entry", entry, settled, err)
				}
				_ = writePrivate(world, fiveHillArenaKey, FiveHillArena{Begin: begin})
			} else {
				_ = writePrivate(world, TeamWestLandWorldKey, TeamWestLandExploreState{Begin: begin})
			}
			frozen, err := e.ExplorationRank(world, unions, actor, id, personal, "rankState", nil)
			if err != nil || frozen.(map[string]any)["myRank"] != int64(2) {
				t.Fatal("world change rewrote frozen rank", frozen, err)
			}
			payload, _ := json.Marshal(actor)
			var reloaded storage.Role
			_ = json.Unmarshal(payload, &reloaded)
			duplicate := personal
			if id == 863 {
				duplicate = 406
			}
			if _, err := e.ExplorationRank(world, unions, &reloaded, id, duplicate, "getRankReward", nil); !IsRefusal(err) {
				t.Fatal("duplicate/alias award", err)
			}
			stranger := &storage.Role{ID: 99, Account: "outsider", Attributes: map[string]any{}}
			stranger.Set(Key(2004, 5037), 1)
			stranger.Set(Key(2004, 8030), 1)
			if _, err := e.ExplorationRank(world, unions, stranger, id, group, "getCommonRankReward", nil); !IsRefusal(err) {
				t.Fatal("outsider reward", err)
			}
		})
	}
}
