package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"sort"
)

func (e *Engine) lycheeRaceWithBoosts(line, exp, startSec, nowSec int64, extra []LycheeSpeedBuff) (map[string]any, error) {
	route := e.Config.Get("LycheeRoute", line)
	if route == nil {
		return nil, Deny("lychee route unavailable")
	}
	car := e.Config.Get("LycheeDonate", 1)
	for _, c := range e.Config.Tables["LycheeDonate"] {
		if c.N("exp") <= exp && (car == nil || c.N("exp") > car.N("exp")) {
			car = c
		}
	}
	if car == nil || car.N("speed") <= 0 {
		return nil, Deny("lychee carriage unavailable")
	}
	effects := append([]LycheeSpeedBuff{}, extra...)
	cities := []gameconfig.Row{}
	for _, raw := range route.A("city") {
		c := e.Config.Get("LycheeCity", gameconfig.Number(raw))
		if c == nil {
			return nil, Deny("lychee route city unavailable")
		}
		cities = append(cities, c)
	}
	sort.Slice(cities, func(i, j int) bool { return cities[i].N("distance") < cities[j].N("distance") })
	begin, until := startSec*1000, max(startSec, nowSec)*1000
	at := begin
	distance := float64(0)
	length := float64(route.N("line_length"))
	cityIndex := 0
	arrived := int64(0)
	for at < until && distance < length {
		for cityIndex < len(cities) && distance+0.000001 >= float64(cities[cityIndex].N("distance")) {
			c := cities[cityIndex]
			if c.N("buff_value") != 0 && c.N("buff_time") > 0 {
				effects = append(effects, LycheeSpeedBuff{Type: 3, StartMs: at, EndMs: at + c.N("buff_time")*1000, Value: c.N("buff_value")})
			}
			cityIndex++
		}
		speed := float64(car.N("speed")) * (1 + float64(route.N("speed_ratio"))/1000)
		next := until
		for _, b := range effects {
			if b.StartMs > at && b.StartMs < next {
				next = b.StartMs
			}
			if b.StartMs <= at && b.EndMs > at {
				switch b.Type {
				case 1:
					speed += float64(b.Value)
				case 2:
					speed -= float64(b.Value)
				case 3:
					speed += float64(car.N("speed")) * float64(b.Value) / 1000
				}
				if b.EndMs < next {
					next = b.EndMs
				}
			}
		}
		speed = math.Max(1, speed)
		target := length
		if cityIndex < len(cities) {
			target = math.Min(target, float64(cities[cityIndex].N("distance")))
		}
		reach := at + max(int64(1), int64(math.Ceil((target-distance)*1000/speed)))
		if reach < next {
			next = reach
		}
		distance += speed * float64(next-at) / 1000
		at = next
		if distance >= length {
			distance = length
			arrived = at
		}
	}
	buff := []any{}
	for _, b := range effects {
		buff = append(buff, b)
	}
	elapsed := max(int64(0), (at-begin)/1000)
	left := max(int64(0), car.N("scale")-elapsed*route.N("loss_speed"))
	return map[string]any{"lineId": line, "initSpeed": car.N("speed"), "sendMs": at, "endMs": arrived, "distance": distance, "leftLyChee": left, "buffInfoList": buff}, nil
}
