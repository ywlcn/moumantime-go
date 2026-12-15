package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestChineseChessCatalogSkinsPurchaseScoreAndReload(t *testing.T) {
	e, r := cnFixture(t)
	if err := e.Grant(r, NewAward(), 101000, 1000); err != nil {
		t.Fatal(err)
	}
	for _, skin := range cnRules.Skins {
		before := Get(r, Key(13005, 101000))
		if _, err := e.ChineseChess(r, "operate", gameconfig.Row{"type": int64(2), "skinId": skin.ID}); err != nil {
			t.Fatal(skin.ID, err)
		}
		if before-Get(r, Key(13005, 101000)) != skin.Cost[0].Count {
			t.Fatal("cost mismatch", skin.ID)
		}
		if _, err := e.ChineseChess(r, "operate", gameconfig.Row{"type": int64(2), "skinId": skin.ID}); !IsRefusal(err) {
			t.Fatal("duplicate skin", skin.ID)
		}
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	s, err := e.cnState(&restored)
	if err != nil {
		t.Fatal(err)
	}
	for _, piece := range cnRules.Chess {
		if got := cnScore(s, piece.ID); got != piece.Score*1100/1000 {
			t.Fatal("native self+target skin score", piece.ID, got)
		}
	}
	data, err := e.ChineseChessData(&restored)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.(map[string]any)["skinData"].([]any)) != 8 {
		t.Fatal("owned skin projection incomplete")
	}
	if _, err := e.ChineseChess(&restored, "operate", gameconfig.Row{"type": int64(2), "skinId": int64(9999)}); !IsRefusal(err) {
		t.Fatal("unknown skin accepted")
	}
}

func TestChineseChessCatalogEvaluationBoundariesAndIdempotency(t *testing.T) {
	e, r := cnFixture(t)
	for i, score := range []int64{0, 49, 50, 99, 100, 199, 200, 349, 350, 1000} {
		s, err := e.cnState(r)
		if err != nil {
			t.Fatal(err)
		}
		s.Game = &cnGame{No: int64(i + 1), Score: score, Chess: []cnPiece{{0, 0, 1, 1001}}, Self: cnPiece{4, 8, 0, 1006}}
		if err = e.cnSave(r, s); err != nil {
			t.Fatal(err)
		}
		before := map[int64]int64{}
		want := cnEvaluation(score)
		for _, p := range want.Rewards {
			before[p.Item] = Get(r, Key(13005, p.Item))
		}
		args := gameconfig.Row{"type": int64(0), "gameNo": s.Game.No}
		if _, err = e.ChineseChess(r, "operate", args); err != nil {
			t.Fatal(err)
		}
		for _, p := range want.Rewards {
			if Get(r, Key(13005, p.Item))-before[p.Item] != p.Count {
				t.Fatal("evaluation preview/grant mismatch", score, p)
			}
		}
		raw, _ := json.Marshal(r)
		if _, err = e.ChineseChess(r, "operate", args); err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(r)
		if string(raw) != string(after) {
			t.Fatal("duplicate settlement changed assets")
		}
	}
}

func TestChineseChessCatalogPreviewSameRules(t *testing.T) {
	e, r := cnFixture(t)
	detail, err := e.GenericActivityDetail(r, 840)
	if err != nil {
		t.Fatal(err)
	}
	dc := detail.(map[string]any)["detailConfig"].(map[string]any)
	var unique struct {
		Chess []struct{ ID, Score int64 }
		Skins []struct {
			ID       int64
			CostList string
		}
	}
	if err = json.Unmarshal([]byte(dc["uniqueConfig"].(string)), &unique); err != nil {
		t.Fatal(err)
	}
	if len(unique.Skins) != 8 || len(unique.Chess) != 7 {
		t.Fatal("catalog not projected")
	}
	for _, skin := range unique.Skins {
		if skin.CostList != cnRewardText(cnSkin(skin.ID).Cost, "|") {
			t.Fatal("skin preview differs")
		}
	}
	params := map[string]string{}
	for _, v := range dc["commonConfig"].(map[string]any)["paramConfig"].([]any) {
		p := v.(map[string]any)
		params[p["param"].(string)] = p["value"].(string)
	}
	for k, want := range cnParameters() {
		if params[k] != want {
			t.Fatal("param mismatch", k)
		}
	}
}
