package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestActivityDetailSkipsConfigTheClientAlreadyHas(t *testing.T) {
	ctx, reg, s, _ := productionWriteSetup(t)
	_, err := ctx.Store.Transaction(s.Account, func() *storage.Role { return ctx.Initialize(s.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5019), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	load := func(seq int64, md5 string) map[string]any {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "activity", Operation: "detailList", Data: []any{map[string]any{"activityId": int64(802), "md5": md5}}})
		if err != nil || out.Response.Code != nil {
			t.Fatal(out.Response.Code, err)
		}
		var detail map[string]any
		for _, push := range out.Pushes {
			if push.OpCode == 1007 {
				t.Fatal("detail list repeated condition progress")
			}
			if push.OpCode != 1002 {
				continue
			}
			list := push.Data.(map[string]any)["activityDataList"].([]any)
			detail = list[0].(map[string]any)
		}
		if detail == nil {
			t.Fatal("missing activity detail")
		}
		return detail
	}
	first := load(10, "")
	cfg, ok := first["detailConfig"].(map[string]any)
	sum, _ := cfg["md5"].(string)
	if !ok || sum == "" || first["conditionDataList"] == nil {
		t.Fatal("first login must include configuration and progress")
	}
	second := load(11, sum)
	if _, exists := second["detailConfig"]; exists {
		t.Fatal("unchanged configuration was sent again")
	}
	if second["conditionDataList"] == nil {
		t.Fatal("progress missing")
	}
	third := load(12, "different")
	if _, exists := third["detailConfig"]; !exists {
		t.Fatal("changed configuration was omitted")
	}
}
