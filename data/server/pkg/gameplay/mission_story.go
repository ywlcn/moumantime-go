package gameplay

import (
	"embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
)

// Recovered verbatim from client virtualFightUtil.play1/play2 itemList and
// fighterList. These are authored tutorial encounters, not ordinary battles.
//
//go:embed storyreports/mission-*.json
var missionStories embed.FS

func (e *Engine) missionStoryResult(r *storage.Role, mission int64) (battle.Result, error) {
	if (mission != 206 && mission != 306) || Get(r, 1030) != mission || Get(r, Key(1022, 102001)) == 0 {
		return battle.Result{}, Deny("tutorial mission requirements incomplete")
	}
	raw, err := missionStories.ReadFile(fmt.Sprintf("storyreports/mission-%d.json", mission))
	if err != nil {
		return battle.Result{}, err
	}
	var report map[string]any
	if err = json.Unmarshal(raw, &report); err != nil {
		return battle.Result{}, err
	}
	fighters := report["fighterList"].([]any)
	self := fighters[0].(map[string]any)
	self["roleId"] = r.ID
	self["leaderFigure"] = Get(r, 3003)
	raw, err = json.Marshal(report)
	if err != nil {
		return battle.Result{}, err
	}
	// The guest lives only in the report: no ownership, team slot or fragments.
	return battle.Result{Win: true, Type: 2, Round: 1, Report: string(raw)}, nil
}
