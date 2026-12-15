package user

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
)

func TestUnionCongratulateLoginSnapshot(t *testing.T) {
	cfg, er := gameconfig.Load("../../../pkg/gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	e := &gameplay.Engine{Config: cfg}
	st, er := storage.New(t.TempDir())
	if er != nil {
		t.Fatal(er)
	}
	defer st.Close()
	r := Initial("congratulate-login")
	r.Set(gameplay.Key(2004, 116), 1)
	r.Set(gameplay.Key(1022, 102029), 1)
	w := &storage.Role{ID: 9000000000003, Account: "\x00system/unions", Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	raw, _ := json.Marshal(&gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{77: {ID: 77, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: r.Account}}}}})
	w.Data["unions"] = raw
	if _, _, er = e.UnionCongratulate(w, r, "initiate", 1001, "", nil); er != nil {
		t.Fatal(er)
	}
	if _, er = st.LoadOrCreate(w.Account, func() *storage.Role { return w }); er != nil {
		t.Fatal(er)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e}}
	pushes, er := m.unionCongratulateLogin(r)
	if er != nil || len(pushes) != 3 {
		t.Fatalf("%v %v", pushes, er)
	}
	for i, p := range pushes {
		if p.OpCode != 611851+i {
			t.Fatal("opcode mismatch")
		}
	}
	if len(pushes[0].Data.(map[string]any)["cards"].([]any)) != 1 {
		t.Fatal("card not restored")
	}
}
