package gameplay

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed catalogs/invitation_rewards.json
var invitationCatalogJSON []byte

type invitationTier struct {
	ID, Threshold int64
	Rewards       []ActivityPrize
}

var invitationTiers = func() []invitationTier {
	var rows []invitationTier
	d := json.NewDecoder(bytes.NewReader(invitationCatalogJSON))
	d.DisallowUnknownFields()
	if err := d.Decode(&rows); err != nil {
		panic(err)
	}
	previous := int64(0)
	for i, row := range rows {
		if row.ID != int64(i+1) || row.Threshold <= previous || len(row.Rewards) == 0 {
			panic("invalid invitation tier")
		}
		previous = row.Threshold
		for _, p := range row.Rewards {
			if p.Item <= 0 || p.Count <= 0 {
				panic("invalid invitation reward")
			}
		}
	}
	if len(rows) == 0 {
		panic("empty invitation tiers")
	}
	return rows
}()

func invitationRewardString(rewards []ActivityPrize) string {
	parts := make([]string, 0, len(rewards))
	for _, p := range rewards {
		parts = append(parts, fmt.Sprintf("%d=%d", p.Item, p.Count))
	}
	return strings.Join(parts, "|")
}
