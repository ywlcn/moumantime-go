package gameplay

import (
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestJoyLifeCivilDrawAnimationProperty(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, id := range []int64{1001, 2001, 2002} {
		p := &JoyLifeCivilization{Kind: 263, StateID: id}
		prop, power := e.joyCivilProperty(p)
		attrs := prop["attrList"].([]any)
		speed := int64(-1)
		for _, raw := range attrs {
			a := raw.(map[string]any)
			if a["attrId"] == int64(5) {
				speed = a["attrValue"].(int64)
			}
		}
		if speed != 0 {
			t.Fatalf("required neutral animation speed absent: %+v", attrs)
		}
		base := e.joyCivilRow("JoylifeState", 263, id).N("attributeAdd")
		if prop["attack"] != base || prop["hp"] != base*10 || power != base {
			t.Fatal("animation changed combat power", prop, power)
		}
	}
}
