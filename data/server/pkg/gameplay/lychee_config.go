package gameplay

import "fmt"

// The original deployment-only CL_LYCHEE_MAX_UNION_CNT is absent from cfg556.
// Local operation uses one real union for each original selection-time window;
// no union, qualification, player, reward, or match is created by this setting.
func (e *Engine) LycheeBackendConfigs() []any {
	capacity := len(e.Config.Constants.A("LYCHEE_SELECT_TIME"))
	if capacity == 0 {
		return []any{}
	}
	return append([]any{map[string]any{"key": "CL_LYCHEE_MAX_UNION_CNT", "value": fmt.Sprintf("1:%d", capacity)}, map[string]any{"key": "CL_LYCHEE_BASE_DONATE_REWARD", "value": "101000=1,1000"}, map[string]any{"key": "CL_LYCHEE_HIGH_DONATE_REWARD", "value": "101000=3,1000"}}, append(append(e.LycheeBoostBackendConfigs(), e.LycheeCombatBackendConfigs()...), e.LycheeRankBackendConfigs()...)...)
}
