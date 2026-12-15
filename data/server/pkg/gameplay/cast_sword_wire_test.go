package gameplay

import (
	"github.com/vmihailenco/msgpack/v5"
	"testing"
)

func TestCastSwordNativeEntityEncoding(t *testing.T) {
	entity := swordEntity{Mate: 103000, Items: map[int64]int64{129001: 1}}
	entity.Paint[0] = swordCell{Level: 1, Favor: 2}
	raw, err := msgpack.Marshal(map[string]any{"entity": entity})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Entity map[string]msgpack.RawMessage `msgpack:"entity"`
	}
	if err = msgpack.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"mateFavor", "mergeTwo", "paint", "score", "highScore", "gameStep", "mateId", "itemList"} {
		if len(wire.Entity[key]) == 0 {
			t.Fatalf("native consumer missing %s", key)
		}
	}
	var paint []map[string]int64
	if err = msgpack.Unmarshal(wire.Entity["paint"], &paint); err != nil {
		t.Fatal(err)
	}
	if len(paint) != 16 || paint[0]["level"] != 1 || paint[0]["favorHeart"] != 2 {
		t.Fatalf("native cells: %v", paint)
	}
	var items map[int64]int64
	if err = msgpack.Unmarshal(wire.Entity["itemList"], &items); err != nil {
		t.Fatal(err)
	}
	if items[129001] != 1 {
		t.Fatal("itemList lost tool count")
	}
}
