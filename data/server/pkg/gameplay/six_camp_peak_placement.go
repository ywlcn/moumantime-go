package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

type SixCampPeakPlacement struct {
	Period int64
	Camp   int64
	Shown  bool
}

func (e *Engine) sixCampPeakPlacement(r *storage.Role) (*SixCampPeakPlacement, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampPeakPlacement](r, "six-camp-peak:placement")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampPeakPlacement{Period: start}
	}
	return v, nil
}

// Called only after the actual Main response resolved frozen qualification.
func (e *Engine) sixCampPeakPlacementOffer(r *storage.Role, camp int64) error {
	v, err := e.sixCampPeakPlacement(r)
	if err != nil {
		return err
	}
	if camp < 101 || camp > 112 || e.Sec() < v.Period+86400 || e.Sec() >= v.Period+144*3600 {
		return nil
	}
	v.Camp = camp
	return writePrivate(r, "six-camp-peak:placement", v)
}
func (e *Engine) SixCampPeakPlacementAck(r *storage.Role, key, value int64) error {
	v, err := e.sixCampPeakPlacement(r)
	if err != nil {
		return err
	}
	if Get(r, Key(2004, 1034)) == 0 || key != Key(51147, v.Period*1000+1) || value < 0 || value > 1 || v.Camp < 101 || v.Camp > 112 || e.Sec() < v.Period+86400 || e.Sec() >= v.Period+144*3600 {
		return Deny("invalid peak placement acknowledgement")
	}
	v.Shown = v.Shown || value == 1
	return writePrivate(r, "six-camp-peak:placement", v)
}
func (e *Engine) SixCampPeakPlacementAttributes(r *storage.Role) ([]any, error) {
	v, err := e.sixCampPeakPlacement(r)
	if err != nil {
		return nil, err
	}
	return []any{fmt.Sprint(Key(51147, v.Period*1000+1)), v.Shown}, nil
}
