package gameplay

import (
 "encoding/json"
 "testing"
 "time"
 "shiguang/pkg/gameconfig"
 "shiguang/pkg/storage"
)

func TestReviewLycheeSettledRankSurvivesOtherGuildDeletion(t *testing.T) {
 cfg, err := gameconfig.Load("../gameconfig/data")
 if err != nil { t.Fatal(err) }
 now := time.Date(2026,10,25,22,0,0,0,time.FixedZone("UTC+8",28800))
 e := &Engine{Config:cfg, Now:func()time.Time{return now}}
 actor := &storage.Role{ID:1,Attributes:map[string]any{}}
 actor.Set(1061,1); actor.Set(Key(2004,6140),true); actor.Set(1052,10)
 joined := now.Add(-40*24*time.Hour).Unix()
 world, unions := &storage.Role{Attributes:map[string]any{}}, &storage.Role{Attributes:map[string]any{}}
 guild := &UnionData{ID:10,Leader:1,Name:"remaining",Created:joined,Members:map[int64]UnionMember{1:{ID:1,Joined:joined}}}
 if err=writePrivate(unions,"unions",&UnionRegistry{Guilds:map[int64]*UnionData{10:guild}});err!=nil{t.Fatal(err)}
 base,err:=e.LycheeBaseData(world,unions,actor,[]*storage.Role{actor});if err!=nil{t.Fatal(err)}
 start:=base.StageTimeList[base.Round-1]/1000
 ledger:=&LycheeSettlements{Servers:map[int64]map[int64]*LycheeSeasonResult{}}
 season:=lycheeSeasonResult(ledger,1,base.StageTimeList[0]/1000)
 season.Rounds[start]=&LycheeRoundResult{Start:start,Round:base.Round,Unions:map[int64]*LycheeUnionResult{
 99:{UnionID:99,Group:base.GroupIndex,Rank:1,Count:200,Name:"archived winner"},
 10:{UnionID:10,Group:base.GroupIndex,Rank:2,Count:100,Name:"remaining",Leader:1,Members:map[int64]int64{1:joined}},
 }}
 if err=writePrivate(world,LycheeSettlementKey,ledger);err!=nil{t.Fatal(err)}
 result,err:=e.LycheeRank(world,unions,actor,[]*storage.Role{actor},"getRank",3,base.GroupIndex,0);if err!=nil{t.Fatal(err)}
 m:=result.(map[string]any)
 var decoded struct{RankInfo []struct{Rank int64;BaseData struct{UnionID int64}}}
 if err=json.Unmarshal([]byte(m["rankList"].(string)),&decoded);err!=nil{t.Fatal(err)}
 for _,row:=range decoded.RankInfo{if row.BaseData.UnionID==10{if row.Rank!=2||m["myRank"]!=int64(2){t.Fatalf("settled rank changed: row=%d myRank=%v; archive=2",row.Rank,m["myRank"])};return}}
 t.Fatal("actual remaining guild missing")
}
