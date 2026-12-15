package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"time"
)

// MRift._tryActiveGuide derives this flag locally from unlock and open-day
// configuration; it is not proof that a battle has been won.
func (e *Engine) riftGuideReady(r *storage.Role) int64 {
	if Get(r, 28073) != 0 {
		return 1
	}
	if Get(r, Key(2004, 5030)) == 0 {
		return 0
	}
	day := int64(time.Unix(e.Sec(), 0).In(time.FixedZone("server", 8*3600)).Weekday())
	if day == 0 {
		day = 7
	}
	for _, soldier := range e.Config.Tables["SoldierType"] {
		row := e.Config.Get("RiftOpenType", 2)
		for _, kind := range e.Config.Get("RiftOpenType", 1).A("type") {
			if gameconfig.Number(kind) == soldier.N("tid") {
				row = e.Config.Get("RiftOpenType", 1)
				break
			}
		}
		for _, open := range row.A("open_day") {
			if gameconfig.Number(open) == day {
				return 1
			}
		}
	}
	return 0
}
