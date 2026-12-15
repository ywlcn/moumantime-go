package gameplay

import (
	"encoding/json"
	"testing"
)

func TestCastSwordFirstResultMarkerIsOnlyPresentation(t *testing.T) {
	e, r := swordFixture(t)
	before, _ := json.Marshal(r)
	if err := e.CastSwordUISetting(r, 1331, 839); err != nil {
		t.Fatal(err)
	}
	if Get(r, 1331) != 839 {
		t.Fatal("marker missing")
	}
	delete(r.Attributes, "1331")
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("presentation write altered gameplay state")
	}
	for _, pair := range [][2]int64{{1331, 0}, {1331, 840}, {Key(1331, 839), 839}, {5331, 839}} {
		if !IsRefusal(e.CastSwordUISetting(r, pair[0], pair[1])) {
			t.Fatal("accepted invalid marker", pair)
		}
	}
	r.Set(Key(2004, 8031), 0)
	if !IsRefusal(e.CastSwordUISetting(r, 1331, 839)) {
		t.Fatal("accepted locked activity")
	}
}
