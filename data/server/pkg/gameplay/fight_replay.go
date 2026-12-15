package gameplay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local reports are scoped to their owner. Their ID is derived from the saved
// record, so legacy records with an empty reportId need no save migration.
func climbReplayResult(r *storage.Role, row map[string]any) (battle.Result, bool) {
	var result battle.Result
	if r.ID <= 0 || gameconfig.Number(row["roleId"]) != r.ID {
		return result, false
	}
	raw, err := json.Marshal(row["result"])
	if err != nil || json.Unmarshal(raw, &result) != nil || result.Report == "" || !json.Valid([]byte(result.Report)) {
		return result, false
	}
	result.ReportID = ""
	identity, err := json.Marshal([]any{r.ID, gameconfig.Number(row["time"]), gameconfig.Number(row["targetId"]), gameconfig.Number(row["targetRank"]), result})
	if err != nil {
		return result, false
	}
	hash := sha256.Sum256(identity)
	// No underscore or three-part hyphen form: original client uses queryReplay.
	result.ReportID = "local" + hex.EncodeToString(hash[:])
	return result, true
}

func (e *Engine) FightReplay(r *storage.Role, id string) (any, error) {
	if len(id) != 69 || id[:5] != "local" {
		return nil, Deny("local fight replay unavailable")
	}
	if data, ok, err := e.teamPveReplay(r, id); ok || err != nil {
		return data, err
	}
	rows, err := e.ClimbReports(r)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result, ok := climbReplayResult(r, row)
		if ok && result.ReportID == id {
			return map[string]any{"fightResult": result}, nil
		}
	}
	return nil, Deny("fight replay missing or expired")
}
