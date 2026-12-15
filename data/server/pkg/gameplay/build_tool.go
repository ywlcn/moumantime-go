package gameplay

import "shiguang/pkg/storage"

func (e *Engine) UnlockBuildTool(r *storage.Role, id int64) error {
	row := e.Config.Get("Tool", id)
	if row == nil {
		return Deny("unknown building tool")
	}
	if Get(r, Key(30020, id)) != 0 {
		return nil
	}
	if row.N("build") > 0 && Get(r, Key(3020, row.N("build"))) == 0 {
		return Deny("tool building locked")
	}
	if row.N("tech") > 0 && Get(r, Key(1012, row.N("tech"))) == 0 {
		return Deny("tool technology required")
	}
	if row.N("pre_tool") > 0 && Get(r, Key(30020, row.N("pre_tool"))) == 0 {
		return Deny("previous tool required")
	}
	if Get(r, Key(2020, row.N("build"))) < row.N("lv") {
		return Deny("tool building level required")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(30020, id), 1)
	return nil
}
