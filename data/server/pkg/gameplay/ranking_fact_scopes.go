package gameplay

// AgeRankingIDs includes every configured ranked age: AgeRankCommand freezes
// all reached ages on each request, not only the requested page's age.
func (e *Engine) AgeRankingIDs() []int64 {
	ids := []int64{}
	for _, row := range e.Config.Tables["Age"] {
		if !row.B("ignore_rank") {
			ids = append(ids, row.N("tid"))
		}
	}
	return ids
}

// RankSummaryScope matches the existing archive's published activities and
// inclusive seven-day settlement window. Activity periods end six days later.
func (e *Engine) RankSummaryScope() (ids []int64, minPeriod, maxPeriod int64) {
	ids = []int64{}
	for _, d := range genericActivityDefinitions() {
		if !d.Publish || d.Rank <= 0 {
			continue
		}
		if row := e.Config.Get("Rank", d.Rank); row != nil && row.N("item") == 0 {
			ids = append(ids, d.ID)
		}
	}
	now := e.Sec()
	return ids, now - 13*86400, now - 6*86400
}
