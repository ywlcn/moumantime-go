package progression

import (
	"shiguang/pkg/gameplay"
	"testing"
)

func TestMobeiStage2EnterNativeUnionTopbar(t *testing.T) {
	f := combatReady(t)
	for _, i := range []int{0, 2} {
		session := f.session(i)
		base := f.call(f.ra, session, "getBaseData", nil)
		okMobei(t, base)
		entered := f.call(f.ra, session, "enter", nil)
		okMobei(t, entered)
		data := entered.Response.Data.(map[string]any)
		enemy, ok := data["enemyUnion"].(*gameplay.MobeiEnemy)
		if !ok || enemy == nil {
			t.Fatal("native Battle.setData skips topbar without enemyUnion")
		}
		want := base.Response.Data.(gameplay.MobeiBase).EnemyUnion
		if want == nil || *enemy != *want {
			t.Fatalf("enter/base enemy mismatch: %#v %#v", enemy, want)
		}
		if enemy.UnionID <= 0 || enemy.Name == "" || enemy.MemberNum <= 0 || enemy.ServerID != 1 || enemy.Flag <= 0 {
			t.Fatal("incomplete original UnionBattleInfo fields", enemy)
		}
		if _, ok := data["playerList"].([]gameplay.MobeiPlayer); !ok {
			t.Fatal("lost player list")
		}
		if session.MobeiView == nil || session.MobeiView.Stage != 2 {
			t.Fatal("lost subscription")
		}
	}
	if f.call(f.ra, f.session(3), "enter", nil).Response.Code == nil {
		t.Fatal("unpaired actor entered")
	}
}
