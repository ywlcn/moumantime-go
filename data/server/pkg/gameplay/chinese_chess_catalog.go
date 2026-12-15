package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

//go:embed catalogs/chinese_chess.json
var chineseChessJSON []byte

type cnSkinRule struct {
	ID, Type, ChessID, Value int64
	Name, Description        string
	Cost                     []ActivityPrize
}
type cnEvaluationRule struct {
	ID, Score int64
	Rewards   []ActivityPrize
}
type cnCatalog struct {
	Version                                                                           int
	FreePlays, WinRound, SpawnLimit, SpawnWave, SkillWaves, ReinforceItem, ReviveItem int64
	EntryCost                                                                         ActivityPrize
	ReviveCosts                                                                       []int64
	WinReward                                                                         []ActivityPrize
	Evaluations                                                                       []cnEvaluationRule
	Chess                                                                             []struct{ ID, Score int64 }
	Skins                                                                             []cnSkinRule
	Parameters                                                                        map[string]string
}

var cnRules = func() cnCatalog {
	var c cnCatalog
	if err := json.Unmarshal(chineseChessJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || c.FreePlays < 0 || c.WinRound <= 0 || c.SpawnLimit < 3 || c.SpawnWave <= 0 || c.SkillWaves <= 0 || len(c.ReviveCosts) == 0 || len(c.Evaluations) == 0 || len(c.Chess) != 7 {
		panic("invalid chinese chess rules")
	}
	last := int64(-1)
	for _, r := range c.Evaluations {
		if r.ID < 1001 || r.ID > 1005 || r.Score <= last || len(r.Rewards) == 0 {
			panic("invalid chess evaluation")
		}
		last = r.Score
	}
	seen := map[int64]bool{}
	for _, s := range c.Skins {
		if seen[s.ID] || s.Value < 0 || s.Value > 1000 || s.ChessID < 1001 || s.ChessID > 1007 || len(s.Cost) == 0 || (s.Type != 1 && s.Type != 2) {
			panic("invalid chess skin")
		}
		seen[s.ID] = true
	}
	for _, n := range c.ReviveCosts {
		if n <= 0 {
			panic("invalid revival cost")
		}
	}
	return c
}()

func cnSkin(id int64) *cnSkinRule {
	for i := range cnRules.Skins {
		if cnRules.Skins[i].ID == id {
			return &cnRules.Skins[i]
		}
	}
	return nil
}
func cnRewardText(prizes []ActivityPrize, sep string) string {
	a := []string{}
	for _, p := range prizes {
		a = append(a, fmt.Sprintf("%d=%d", p.Item, p.Count))
	}
	return strings.Join(a, sep)
}
func cnParameters() map[string]string {
	p := map[string]string{}
	for k, v := range cnRules.Parameters {
		p[k] = v
	}
	p["BIGCHESS_BOARD_XY"] = fmt.Sprintf("%d*%d", cnBoardWidth, cnBoardHeight)
	p["BIGCHESS_FREE_PLAYNUM"] = fmt.Sprint(cnRules.FreePlays)
	p["BIGCHESS_WIN_ROUND"] = fmt.Sprint(cnRules.WinRound)
	p["BIGCHESS_SKILL_WAVE_NUM"] = fmt.Sprint(cnRules.SkillWaves)
	p["BIGCHESS_WIN_REWARD"] = cnRewardText(cnRules.WinReward, "|")
	p["BIGCHESS_ITEM"] = cnRewardText([]ActivityPrize{cnRules.EntryCost}, "|")
	p["BIGCHESS_REINFORCE_CARD"] = fmt.Sprint(cnRules.ReinforceItem)
	scores, rewards, costs := []string{}, []string{}, []string{}
	for _, r := range cnRules.Evaluations {
		scores = append(scores, fmt.Sprintf("%d;%d", r.ID, r.Score))
		rewards = append(rewards, cnRewardText(r.Rewards, ";"))
	}
	for _, v := range cnRules.ReviveCosts {
		costs = append(costs, strconv.FormatInt(v, 10))
	}
	p["BIGCHESS_EVALUATE_SCORE"] = strings.Join(scores, "|")
	p["BIGCHESS_EVALUATE_REWARD"] = strings.Join(rewards, "|")
	p["BIGCHESS_REBORN_COST"] = strings.Join(costs, "|")
	return p
}
func cnEvaluation(score int64) cnEvaluationRule {
	chosen := cnRules.Evaluations[0]
	for _, r := range cnRules.Evaluations {
		if score >= r.Score {
			chosen = r
		}
	}
	return chosen
}
func (e *Engine) cnGrant(r *storage.Role, a *Award, prizes []ActivityPrize) error {
	for _, p := range prizes {
		if err := e.Grant(r, a, p.Item, p.Count); err != nil {
			return err
		}
	}
	return nil
}
