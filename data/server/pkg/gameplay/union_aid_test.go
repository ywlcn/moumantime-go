package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionAidResearchTypesRepeatAndWallBonus(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	for typ, schema := range unionAidSchemas {
		t.Run(schema.table, func(t *testing.T) {
			owner := &storage.Role{ID: 1, Account: "owner", Attributes: map[string]any{}}
			helper := &storage.Role{ID: 2, Account: "helper", Attributes: map[string]any{}}
			shared := &storage.Role{ID: 3, Account: "shared", Attributes: map[string]any{}}
			g := &UnionData{ID: 1000001, Level: 1, WallMile: 30, Members: map[int64]UnionMember{1: {ID: 1, Account: "owner", Job: 1}, 2: {ID: 2, Account: "helper", Job: 4}}}
			for _, r := range []*storage.Role{owner, helper} {
				r.Set(Key(2004, 116), 1)
				e.projectUnion(r, g)
			}
			row := cfg.Tables[schema.table][0]
			owner.Set(schema.tid, row.N("tid"))
			owner.Set(schema.start, now.Unix()-10)
			owner.Set(schema.end, now.Unix()+10000)
			if err = writePrivate(shared, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{g.ID: g}}); err != nil {
				t.Fatal(err)
			}
			roles := map[string]*storage.Role{"owner": owner, "helper": helper, "shared": shared}
			call := func(r *storage.Role, op string) (any, error) {
				return e.UnionCommand(shared, roles, r, op, map[string]any{"type": int64(typ)})
			}
			if _, err = call(owner, "unionAid"); err != nil {
				t.Fatal(err)
			}
			if Get(helper, 23051) != 1 || Get(owner, schema.flag) != 1 {
				t.Fatal("request flags not projected")
			}
			if _, err = call(owner, "aidOthers"); err == nil {
				t.Fatal("self help accepted")
			}
			_, seconds, err := e.aidLimits(owner)
			if err != nil || seconds <= 60 {
				t.Fatalf("wall time bonus missing %d %v", seconds, err)
			}
			if _, err = call(helper, "aidOthers"); err != nil {
				t.Fatal(err)
			}
			if Get(owner, schema.end) != now.Unix()+10000-seconds || Get(owner, schema.reduced) != seconds {
				t.Fatal("wrong time reduction")
			}
			if Get(helper, 23051) != 0 {
				t.Fatal("help red dot retained")
			}
			if _, err = call(helper, "aidOthers"); err == nil {
				t.Fatal("duplicate help accepted")
			}
			result, err := call(owner, "getAidList")
			if err != nil {
				t.Fatal(err)
			}
			list := result.([]map[string]any)
			if len(list) != 1 || list[0]["count"] != int64(1) {
				t.Fatal("help list incomplete")
			}
			owner.Set(schema.end, now.Unix())
			result, err = call(owner, "getAidList")
			if err != nil || len(result.([]map[string]any)) != 0 {
				t.Fatal("completed research retained")
			}
			if Get(owner, schema.flag) != 0 {
				t.Fatal("finished aid flag retained")
			}
		})
	}
}
