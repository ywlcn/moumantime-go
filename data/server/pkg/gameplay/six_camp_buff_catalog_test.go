package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSixCampBuffCatalogAndPeakSchedule(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Unix(1800000000, 0) }
	r := &storage.Role{ID: 11, Account: "buff-config", Attributes: map[string]any{}}
	r.Set(Key(2004, 1034), 1)
	fixtures := map[string]any{}
	for _, id := range []int64{812, SixCampPeakActivityID, 859, 860, 861} {
		var detail any
		var err error
		switch id {
		case 812:
			detail, err = e.SixCampDetail(r, id)
		case SixCampPeakActivityID:
			detail, err = e.SixCampPeakDetail(r)
		default:
			p, _ := SixCampVariant(id)
			r.Set(Key(2004, p.Module), 1)
			detail, err = e.SixCampVariantDetail(r, id)
		}
		if err != nil {
			t.Fatal(id, err)
		}
		dc := detail.(map[string]any)["detailConfig"].(map[string]any)
		var unique map[string]json.RawMessage
		if err = json.Unmarshal([]byte(dc["uniqueConfig"].(string)), &unique); err != nil {
			t.Fatal(err)
		}
		var buffs []struct {
			BuffID                 int64
			Name, Desc, BuffEffect string
		}
		if err = json.Unmarshal(unique["sixCampBuffConfigs"], &buffs); err != nil {
			t.Fatal(err)
		}
		if len(buffs) != 3 {
			t.Fatal("missing native buff definitions", id)
		}
		for i, b := range buffs {
			if b.BuffID != int64(i+1) || b.Name == "" || !strings.Contains(b.Desc, "尚未激活") || b.BuffEffect != "0|0" {
				t.Fatal("invalid inactive buff", id, b)
			}
		}
		var promote []struct {
			Score, Reward string
			Up            int64
		}
		if err = json.Unmarshal(unique["sixCampPromoteConfigs"], &promote); err != nil {
			t.Fatal(err)
		}
		if len(promote) != 3 {
			t.Fatal("empty native schedule", id)
		}
		if id == SixCampPeakActivityID {
			for _, p := range promote {
				if len(strings.Split(p.Score, "|")) != 12 || p.Reward != "" || p.Up != 0 {
					t.Fatal("invented peak promotion", p)
				}
			}
		}
		fixtures[strconv.FormatInt(id, 10)] = dc
	}
	params := map[string]string{}
	sixCampInactiveBuffParameters(params)
	if params["SIX_CAMP_REFRESH_BUFF_RANGE"] != "1|2|3" || params["SIX_CAMP_CITY_EVENT_TIME"] != "11|12|14;17|18|20" {
		t.Fatal(params)
	}
	if file := os.Getenv("SHIGUANG_SIX_CAMP_CONFIG_FIXTURE"); file != "" {
		b, _ := json.Marshal(fixtures)
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
