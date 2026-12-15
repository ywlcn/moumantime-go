package progression

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestPetFightRealRolesConcurrentSettleRefundAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	nonce := time.Now().UnixNano()
	world := fmt.Sprintf("\x00test/pet-fight-%d", nonce)
	reg := func(store *storage.Store) *message.Registry {
		r := message.NewRegistry()
		(&Module{Context: &message.Context{Store: store, Initialize: user.Initial, Engine: e}}).registerPetFightWorld(r, world)
		return r
	}
	ra, rb := reg(a), reg(b)
	sessions := []*message.Session{}
	for i := 0; i < 3; i++ {
		account := fmt.Sprintf("pet-fight-%d-%d", nonce, i)
		role, er := a.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 970), 1)
			r.Set(gameplay.Key(2004, 975), 1)
			if i == 2 {
				r.Set(1061, 2)
			}
			for _, pet := range []int64{115018, 115019} {
				r.Set(gameplay.Key(1071, pet), true)
				r.Set(gameplay.Key(2071, pet), 1)
			}
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: role.ID, Authenticated: true})
	}
	call := func(reg *message.Registry, index int, op string, pet int64) (message.Result, error) {
		data := map[string]any{"activityId": gameplay.PetFightActivityID}
		if op == "addPet" {
			data["petTid"] = pet
		}
		return reg.Dispatch(sessions[index], proto.Request{Sequence: 1, Module: "petFight", Operation: op, Data: data})
	}
	wires := map[string][]byte{}
	check := func(index int, op string, pet int64, success bool) message.Result {
		t.Helper()
		out, err := call(ra, index, op, pet)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(index, op, out.Response.Code, err)
		}
		if success {
			wire, er := msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
			wires[op] = wire
		}
		return out
	}
	roomID := func(out message.Result) int64 {
		return out.Response.Data.(map[string]any)["roomInfo"].(map[string]any)["id"].(int64)
	}
	first := roomID(check(0, "getRoomInfo", 0, true))
	if roomID(check(1, "getRoomInfo", 0, true)) != first {
		t.Fatal("same-server players did not match")
	}
	if roomID(check(2, "getRoomInfo", 0, true)) == first {
		t.Fatal("cross-server room leak")
	}
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := ra
			if i%2 != 0 {
				r = rb
			}
			out, err := call(r, 0, "addPet", 115018)
			results <- err == nil && out.Response.Code == nil
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for ok := range results {
		if ok {
			wins++
		}
	}
	if wins != 1 {
		t.Fatal("duplicate room entry", wins)
	}
	check(0, "addPet", 115019, true)
	check(0, "addPet", 115001, false)
	check(1, "addPet", 115018, true)
	done := check(1, "addPet", 115019, true)
	room := done.Response.Data.(map[string]any)["roomInfo"].(map[string]any)
	info := room["info"].(map[string]any)
	if len(info["petList"].([]any)) != 4 || len(info["roleIdList"].([]int64)) != 2 || len(info["recordList"].([]any)) != 3 {
		t.Fatal("incomplete tournament report", info)
	}
	check(1, "addPet", 115019, false) // Replay after completion needs report acknowledgement.
	for i := 0; i < 2; i++ {
		out := check(i, "getSettleRoom", 0, true)
		if roomID(out) != first {
			t.Fatal("wrong player settlement")
		}
		check(i, "getSettleRoom", 0, true)
		history := check(i, "getJoinRoomList", 0, true).Response.Data.([]any)
		if len(history) != 1 {
			t.Fatal("missing or duplicate history", len(history))
		}
	}
	load := func(store *storage.Store, index int) *storage.Role {
		t.Helper()
		r, err := store.LoadOrCreate(sessions[index].Account, func() *storage.Role { return user.Initial(sessions[index].Account) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if gameplay.Get(load(a, 0), 3115)+gameplay.Get(load(b, 1), 3115) != 70 {
		t.Fatal("settlement score duplicated or missing")
	}
	check(0, "getRoomInfo", 0, true)
	check(1, "getRoomInfo", 0, true)
	flag := gameplay.Get(load(a, 0), 8115)
	check(0, "getRoomInfo", 0, true)
	if gameplay.Get(load(a, 0), 8115) != flag {
		t.Fatal("unchanged room query retriggers original client update_flag polling")
	}
	peerFlag := gameplay.Get(load(b, 1), 8115)
	// The second daily entry costs one ticket. One participant times out: its
	// fee and daily opportunity return in the same actor+world transaction.
	if _, err = a.Transaction(sessions[0].Account, func() *storage.Role { return user.Initial(sessions[0].Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110219), 1); return nil }); err != nil {
		t.Fatal(err)
	}
	check(0, "addPet", 115018, true)
	if gameplay.Get(load(b, 1), 8115) <= peerFlag {
		t.Fatal("room peer did not receive committed refresh flag")
	}
	if gameplay.Get(load(a, 0), gameplay.Key(13005, 110219)) != 0 {
		t.Fatal("paid entry not charged")
	}
	now = now.Add(31 * time.Second)
	returned := check(0, "getRoomInfo", 0, true).Response.Data.(map[string]any)
	if len(returned["joinList"].([]any)) != 1 || gameplay.Get(load(b, 0), gameplay.Key(13005, 110219)) != 1 || gameplay.Get(load(a, 0), gameplay.Key(2115, 115018)) != 1 {
		t.Fatal("timeout refund/participation restoration", returned)
	}
	check(0, "getRoomInfo", 0, true)
	if gameplay.Get(load(a, 0), gameplay.Key(13005, 110219)) != 1 {
		t.Fatal("duplicate refund")
	}
	// Inject failure after an accepted debit; both the fee and room entry roll back.
	actorBefore, _ := json.Marshal(load(a, 0))
	sharedBefore, err := a.LoadOrCreate(world, func() *storage.Role { r := petFightInitial(); r.Account = world; return r })
	if err != nil {
		t.Fatal(err)
	}
	worldBefore, _ := json.Marshal(sharedBefore)
	_, err = a.TransactionMany(map[string]func() *storage.Role{sessions[0].Account: func() *storage.Role { return user.Initial(sessions[0].Account) }, world: func() *storage.Role { r := petFightInitial(); r.Account = world; return r }}, func(roles map[string]*storage.Role) error {
		if _, er := e.PetFightCommand(roles[world], roles[sessions[0].Account], gameplay.PetFightActivityID, "addPet", 115018); er != nil {
			return er
		}
		return errors.New("injected failure after paid room entry")
	})
	if err == nil {
		t.Fatal("missing rollback failure")
	}
	actorAfter, _ := json.Marshal(load(b, 0))
	sharedAfter, _ := b.LoadOrCreate(world, func() *storage.Role { r := petFightInitial(); r.Account = world; return r })
	worldAfter, _ := json.Marshal(sharedAfter)
	if string(actorBefore) != string(actorAfter) || string(worldBefore) != string(worldAfter) {
		t.Fatal("multi-role rollback leaked")
	}
	reopened := open()
	defer reopened.Close()
	if gameplay.Get(load(reopened, 0), 3115) != gameplay.Get(load(a, 0), 3115) || gameplay.Get(load(reopened, 0), gameplay.Key(13005, 110219)) != 1 {
		t.Fatal("reopen lost committed score/refund")
	}
	// A different server cannot query a room by injecting a foreign room ID.
	foreign, er := ra.Dispatch(sessions[2], proto.Request{Sequence: 5, Module: "petFight", Operation: "getSettleRoom", Data: map[string]any{"activityId": gameplay.PetFightActivityID, "roomId": first}})
	if er != nil || foreign.Response.Code == nil {
		t.Fatal("foreign settlement exposed", er)
	}
	if path := os.Getenv("SHIGUANG_PET_FIGHT_WIRE"); path != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
