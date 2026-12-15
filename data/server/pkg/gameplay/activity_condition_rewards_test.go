package gameplay

import "testing"

func TestConditionRewardEncodingPreservesChoices(t *testing.T) {
	for _, tc := range []struct {
		name  string
		slots ActivitySlots
		want  string
	}{
		{"empty", nil, ""},
		{"single fixed", ActivitySlots{{{101000, 5}}}, "101000=5"},
		{"multiple fixed", ActivitySlots{{{101000, 5}}, {{137002, 2}}}, "101000=5|137002=2"},
		{"single choice", ActivitySlots{{{101000, 5}, {137002, 2}}}, "101000=5|137002=2;"},
		{"mixed", ActivitySlots{{{101000, 5}}, {{137002, 2}, {137008, 3}}}, "101000=5;137002=2|137008=3"},
		{"zero count selector", ActivitySlots{{{101000, 0}}}, "101000=0;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := conditionPrizeString(tc.slots); got != tc.want {
				t.Fatalf("condition encoding %q, want %q", got, tc.want)
			}
		})
	}
	if got := prizeString(ActivitySlots{{{101000, 5}}}); got != "101000=5;" {
		t.Fatal("mall slot encoding must remain unchanged", got)
	}
}
