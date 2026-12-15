package game

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"testing"
)

func TestSixCampProjectionNewWiring(t *testing.T) {
	s, e := storage.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	c := &message.Context{Store: s}
	r := New(c).Registry
	if r.ProjectFrame == nil {
		t.Fatal("actual game.New omitted gateway projection")
	}
	frame := map[string]any{"t": 123}
	out, e := r.ProjectFrame(&message.Session{}, frame)
	if e != nil || out.(map[string]any)["t"] != 123 {
		t.Fatal("default normal traffic altered", e)
	}
}
