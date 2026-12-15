package gameplay

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestLoveForeverShowAudienceList(t *testing.T) {
	s := &loveShow{ID: 1, Sender: 10, Receiver: 20}
	empty := loveShowView(s, 10)
	if list, ok := empty["ridList"].([]int64); !ok || list == nil || len(list) != 0 {
		t.Fatal("empty audience must encode []", empty)
	}
	raw, err := json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err = json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if _, ok := wire["ridList"].([]any); !ok {
		t.Fatal("nil audience on wire", string(raw))
	}
	s.Joined = map[int64]bool{31: true, 29: true, 30: false}
	filled := loveShowView(s, 29)
	if !reflect.DeepEqual(filled["ridList"], []int64{31}) || filled["meJoin"] != true {
		t.Fatal("audience not committed and stable", filled)
	}
	if s.Joined[30] {
		t.Fatal("view mutated attendance")
	}
}
