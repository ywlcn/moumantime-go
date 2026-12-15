package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

type SixCampPeakIntro struct {
	Period int64
	Shown  bool
}

func (e *Engine) sixCampPeakIntro(r *storage.Role) (*SixCampPeakIntro, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampPeakIntro](r, "six-camp-peak:intro")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampPeakIntro{Period: start}
	}
	return v, nil
}
func (e *Engine) SixCampPeakIntroAck(r *storage.Role, key, value int64) error {
	v, err := e.sixCampPeakIntro(r)
	if err != nil {
		return err
	}
	if Get(r, Key(2004, 1034)) == 0 || key != Key(12147, v.Period*1000) || value < 0 || value > 1 || e.Sec() < v.Period || e.Sec() >= v.Period+24*3600 {
		return Deny("invalid peak intro acknowledgement")
	}
	v.Shown = v.Shown || value == 1
	return writePrivate(r, "six-camp-peak:intro", v)
}
func (e *Engine) SixCampPeakIntroAttributes(r *storage.Role) ([]any, error) {
	v, err := e.sixCampPeakIntro(r)
	if err != nil {
		return nil, err
	}
	return []any{fmt.Sprint(Key(12147, v.Period*1000)), v.Shown}, nil
}
