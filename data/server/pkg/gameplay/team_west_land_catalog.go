package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

//go:embed catalogs/team_west_land.json
var westLandCatalogJSON []byte

type westLandCatalogEvent struct {
	ID, Type, Score, HP, RestoreEnergy int64
	Rewards                            []ActivityPrize
}
type westLandEventWeight struct{ ID, Weight int64 }
type westLandCatalogChapter struct {
	ID      int64
	Events  []westLandEventWeight
	Rewards []ActivityPrize
}

var westLandCatalog = func() struct {
	Version  int64
	Events   []westLandCatalogEvent
	Chapters []westLandCatalogChapter
} {
	var c struct {
		Version  int64
		Events   []westLandCatalogEvent
		Chapters []westLandCatalogChapter
	}
	if err := json.Unmarshal(westLandCatalogJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Chapters) != 300 {
		panic("invalid west land catalog")
	}
	seen := map[int64]bool{}
	for _, event := range c.Events {
		if seen[event.ID] || event.ID <= 0 || event.Score < 0 || event.HP <= 0 || len(event.Rewards) != 1 {
			panic("invalid west land event")
		}
		if event.Type != 11 && event.Type != 12 && event.Type != 21 && event.Type != 41 {
			panic("unsupported west land event type")
		}
		if event.Rewards[0].Item <= 0 || event.Rewards[0].Count <= 0 {
			panic("invalid west land event reward")
		}
		seen[event.ID] = true
	}
	for i, chapter := range c.Chapters {
		if chapter.ID != int64(i+1) || len(chapter.Events) == 0 || len(chapter.Rewards) == 0 {
			panic("invalid west land chapter")
		}
		for _, row := range chapter.Events {
			if !seen[row.ID] || row.Weight <= 0 {
				panic("invalid west land event weight")
			}
		}
		for _, reward := range chapter.Rewards {
			if reward.Item <= 0 || reward.Count <= 0 {
				panic("invalid west land chapter reward")
			}
		}
	}
	return c
}()

func westLandEventConfig(id int64) westLandCatalogEvent {
	for _, row := range westLandCatalog.Events {
		if row.ID == id {
			return row
		}
	}
	return westLandCatalogEvent{}
}
func westLandChapterConfig(id int64) westLandCatalogChapter {
	if id < 1 || id > int64(len(westLandCatalog.Chapters)) {
		return westLandCatalogChapter{}
	}
	return westLandCatalog.Chapters[id-1]
}
func westLandPickEvent(chapter int64, seed uint64) int64 {
	rows := westLandChapterConfig(chapter).Events
	total := int64(0)
	for _, row := range rows {
		total += row.Weight
	}
	if total <= 0 {
		return 0
	}
	n := int64(seed % uint64(total))
	for _, row := range rows {
		if n < row.Weight {
			return row.ID
		}
		n -= row.Weight
	}
	return 0
}
func westLandEventWeights(chapter westLandCatalogChapter) string {
	parts := []string{}
	for _, row := range chapter.Events {
		parts = append(parts, fmt.Sprintf("%d=%d", row.ID, row.Weight))
	}
	return strings.Join(parts, "|")
}
func westLandRewardPreview(prizes []ActivityPrize) *Award {
	award := NewAward()
	for _, p := range prizes {
		award.IDs = append(award.IDs, Key(13005, p.Item))
		award.Counts = append(award.Counts, p.Count)
	}
	return award
}
func (e *Engine) grantWestLandPrizes(actor *storage.Role, award *Award, prizes []ActivityPrize) error {
	if len(prizes) == 0 {
		return Deny("teamWestLand reward configuration unavailable")
	}
	for _, p := range prizes {
		if err := e.Grant(actor, award, p.Item, p.Count); err != nil {
			return err
		}
	}
	return nil
}
