package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func assertJoyLifePlayback(t *testing.T, frames []JoyLifeFrame) {
	t.Helper()
	if len(frames) < 2 {
		t.Fatal("missing playback")
	}
	last := frames[len(frames)-1]
	if last.AttackerType != 0 || len(last.Defenders) != 0 || last.Winner == 0 {
		t.Fatal("missing terminal timing marker", last)
	}
	for i := 1; i < len(frames); i++ {
		if frames[i].Time-frames[i-1].Time < 2000 {
			t.Fatal("overlapping attack slots")
		}
	}
}

func TestJoyLifeEffectSavedPlaybackNormalization(t *testing.T) {
	f := &JoyLifeFight{Started: 1000, Frames: []JoyLifeFrame{{Num: 1, Time: 1500, AttackerType: 1, Attacker: JoyLifeHit{ID: 9, HP: 100}, Defenders: []JoyLifeHit{{ID: 1, HP: 0, Harm: 25}}, Winner: 1}}, Points: []JoyLifeBattlePoint{{PlayerHP: 100, EnemyHP: []int64{25}}}, Won: true}
	f.preparePlayback()
	assertJoyLifePlayback(t, f.Frames)
	f.preparePlayback()
	assertJoyLifePlayback(t, f.Frames)
	if len(f.Frames) != 2 || len(f.Points) != 1 || !f.Won || f.Frames[0].Defenders[0].Harm != 25 || f.Frames[0].Attacker.HP != 100 {
		t.Fatal("timing changed combat state")
	}
}

func TestJoyLifeEffectBranchesWinClaimAndRollback(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()

	account := fmt.Sprintf("joy-battle-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 123, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	forced := errors.New("forced rollback")
	call := func(s *storage.Store, op string, mission, x, y int64, abort bool) (any, error) {
		var out any
		_, err := s.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			out, er = e.JoyLifePVECommand(r, op, 814, mission, x, y)
			if er == nil && abort {
				return forced
			}
			return er
		})
		return out, err
	}
	if _, err = call(a, "missionEnterFloor", 10001, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "exploreGrid", 10001, 1, 0, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	out, err := call(a, "exploreGrid", 10001, 1, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	frames := out.(map[string]any)["battleResultList"].([]JoyLifeFrame)
	assertJoyLifePlayback(t, frames)
	if len(frames) < 2 || frames[len(frames)-1].Winner != 1 {
		t.Fatal("bare realm should defeat low NPCs", frames)
	}
	branch := func(op string, num, id int64, abort bool) (any, error) {
		var out any
		_, er := a.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			out, er = e.JoyLifeBattleBranch(r, op, 814, num, id)
			if er == nil && abort {
				return forced
			}
			return er
		})
		return out, er
	}
	if _, err = branch("battleOpenSkill", 1, 0, false); !IsRefusal(err) {
		t.Fatal("unearned skill", err)
	}
	if _, err = branch("battleNpcSelect", 1, 999, false); !IsRefusal(err) {
		t.Fatal("invalid target", err)
	}
	if _, err = branch("battleNpcSelect", 1, 2, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	// Two independent Store instances race the same branch: exactly one may commit.
	b := open()
	defer b.Close()
	type branchResult struct {
		out any
		err error
	}
	results := make(chan branchResult, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 != 0 && os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
			s = b
		}
		go func(s *storage.Store) {
			var v any
			_, er := s.Transaction(account, maker, func(r *storage.Role) error {
				var inner error
				v, inner = e.JoyLifeBattleBranch(r, "battleNpcSelect", 814, 1, 2)
				return inner
			})
			results <- branchResult{v, er}
		}(s)
	}
	wins := 0
	for i := 0; i < 12; i++ {
		r := <-results
		if r.err == nil {
			wins++
			out = r.out
		} else if !IsRefusal(r.err) {
			t.Fatal(r.err)
		}
	}
	if wins != 1 {
		t.Fatalf("branch commits=%d, want 1", wins)
	}
	frames = out.(map[string]any)["battleResultList"].([]JoyLifeFrame)
	if frames[0].Defenders[0].ID != 2 {
		t.Fatal("target branch did not change simulation")
	}
	if _, err = branch("battleNpcSelect", 1, 1, false); !IsRefusal(err) {
		t.Fatal("stale branch", err)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeEventCommand(r, "eventAwardGet", 814, 10001, 1, 0, 0)
		return er
	})
	if err != nil {
		t.Fatal("actual low power victory not paid", err)
	}
	if _, err = branch("battleNpcSelect", 2, 1, false); !IsRefusal(err) {
		t.Fatal("claimed battle rewound", err)
	}
	// Isolated skill fixture: original HP-only armor and skill-slot equipment.
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		p, er := e.joyLifePractice(r)
		if er != nil {
			return er
		}
		f := joyLifeForge(p)
		for _, row := range cfg.Tables["JoylifeEquipment"] {
			kind := row.N("type")
			if row.N("activity_type") == 220 && row.N("quality") == 1 && (kind == 4 || kind == 12) {
				lv := int64(1)
				if kind == 4 {
					lv = 300
				}
				f.Equipped[kind] = &JoyLifeEquipment{EquipmentID: row.N("id"), BaseLv: lv, AttrAdvanceList: []any{}}
			}
		}
		return writePrivate(r, joyLifeStateKey, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "exploreGrid", 10001, 1, 4, false); err != nil {
		t.Fatal(err)
	}
	r, err := a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.joyLifePractice(r)
	if err != nil {
		t.Fatal(err)
	}
	f := p.PVE.Battle
	var at int64
	for i, pt := range f.Points {
		if pt.Anger >= 100 && pt.PlayerHP > 0 {
			at = int64(i + 1)
			break
		}
	}
	if at == 0 {
		t.Fatal("combat did not produce skill charge")
	}
	out, err = branch("battleOpenSkill", at, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	frames = out.(map[string]any)["battleResultList"].([]JoyLifeFrame)
	if frames[0].Skill != 1 || frames[0].Attacker.Anger != 0 || len(frames[0].Defenders) != 2 {
		t.Fatal("skill did not spend actual anger/attack enemies", frames[0])
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, err = e.joyLifePractice(r)
	if err != nil {
		t.Fatal(err)
	}
	if p.PVE.Battle.BranchFloor != at || !p.PVE.Battle.Won {
		t.Fatal("branch lost on reopen")
	}
}
