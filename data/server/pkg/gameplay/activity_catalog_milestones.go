package gameplay

// Additional milestones reuse the native presentation category of their
// original goal, while retaining their own threshold, rewards and claim key.
func decorateActivityMilestones(d ActivityDefinition, detail map[string]any) {
	common := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	rows := map[int64]map[string]any{}
	for _, value := range common["conditionConfig"].([]any) {
		row := value.(map[string]any)
		rows[row["conditionId"].(int64)] = row
	}
	for _, c := range d.Conditions {
		if c.SourceID == 0 {
			continue
		}
		source, target := rows[c.SourceID], rows[c.ID]
		if source == nil || target == nil {
			continue
		}
		for _, key := range []string{"type", "title", "desc", "extendParam", "extendParam2", "group", "jumpId", "refresh", "serverRound"} {
			target[key] = source[key]
		}
		// TileMerge goals carry [mergeCount, cellTid]. Keep the cell identity
		// while raising only the count, or the native icon row dereferences nil.
		if d.ID == CastSwordActivityID && c.SourceID == 1 {
			params := target["param"].([]string)
			base := source["param"].([]string)
			target["param"] = append(append([]string(nil), params[:1]...), base[1:]...)
		}
	}
}
