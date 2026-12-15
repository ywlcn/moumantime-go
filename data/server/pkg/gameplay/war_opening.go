package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Local seven-day simulation preserves cfg556 opening intervals. Its last city
// opens on day five. Only the client opening epoch shifts; real season bounds do not.
func (e *Engine) warOpeningBase(r *storage.Role) (int64, error) {
	index := Get(r, 84041)
	field := "open_time"
	if Get(r, 62041) != 0 {
		field = "mess_open_time"
	}
	latest := int64(0)
	found := false
	validIndex := false
	for _, city := range e.Config.Tables["WarCity"] {
		if city.N("map") != Get(r, 71041) {
			continue
		}
		found = true
		offsets := city.A(field)
		if index < 0 || index >= int64(len(offsets)) {
			continue
		}
		validIndex = true
		latest = max(latest, gameconfig.Number(offsets[index]))
	}
	if !found {
		return 0, Deny("war opening map missing")
	}
	if !validIndex {
		return 0, Deny("invalid war opening configuration index")
	}
	return Get(r, 36041) - max(int64(0), latest-5*86400), nil
}
func (e *Engine) warCityOpeningCheck(r *storage.Role, cityID int64) error {
	city := e.Config.Get("WarCity", cityID)
	if city == nil || city.N("map") != Get(r, 71041) {
		return Deny("war opening map mismatch")
	}
	base, err := e.warOpeningBase(r)
	if err != nil {
		return err
	}
	field := "open_time"
	if Get(r, 62041) != 0 {
		field = "mess_open_time"
	}
	offsets := city.A(field)
	index := Get(r, 84041)
	offset := int64(0)
	if index < int64(len(offsets)) {
		offset = gameconfig.Number(offsets[index])
	}
	if offset > 0 && e.Sec() < base+offset {
		return Deny("city not open yet")
	}
	return nil
}
func (e *Engine) warEventOpeningTime(r *storage.Role, offset int64) int64 {
	if offset == 0 {
		return 0
	}
	base, err := e.warOpeningBase(r)
	if err != nil {
		return 1 << 62
	}
	return base + offset
}
