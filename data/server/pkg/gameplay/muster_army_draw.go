package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

type musterDrawRow struct {
	ID, Level, Weight, Item, Count int64
	Pool                           string
}

//go:embed catalogs/muster_draws.json
var musterDrawJSON []byte
var musterDrawCatalog = func() struct {
	Version   int
	Guarantee int64
	Rows      []musterDrawRow
} { var c struct {
	Version   int
	Guarantee int64
	Rows      []musterDrawRow
}; if err := json.Unmarshal(musterDrawJSON, &c); err != nil {
	panic(err)
}; if c.Version != 1 || c.Guarantee < 1 || len(c.Rows) != 10 {
	panic("invalid muster draw catalog")
}; return c }()

func musterDrawConfig() []any {
	out := []any{}
	for _, row := range musterDrawCatalog.Rows {
		reward, figure := fmt.Sprintf("%d=%d", row.Item, row.Count), "0|1"
		if row.Pool != "" {
			reward = activityPoolString(row.Pool, ";")
			figures := make([]string, len(activityRewardPools[row.Pool]))
			for i := range figures {
				figures[i] = "0|1"
			}
			figure = strings.Join(figures, ";")
		}
		out = append(out, map[string]any{"id": row.ID, "lv": row.Level, "weight": row.Weight, "reward": reward, "figure": figure})
	}
	return out
}
func musterChooseDraw(st *musterState) (musterDrawRow, error) {
	if st.DrawMisses >= musterDrawCatalog.Guarantee-1 {
		return musterDrawCatalog.Rows[0], nil
	}
	total := int64(0)
	for _, row := range musterDrawCatalog.Rows {
		total += row.Weight
	}
	value, err := randomBelow(total)
	if err != nil {
		return musterDrawRow{}, err
	}
	for _, row := range musterDrawCatalog.Rows {
		if value < row.Weight {
			return row, nil
		}
		value -= row.Weight
	}
	return musterDrawRow{}, Deny("invalid muster draw weights")
}
