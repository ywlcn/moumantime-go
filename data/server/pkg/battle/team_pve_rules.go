package battle

import (
	"math/big"
	"shiguang/pkg/gameconfig"
)

// Documented local TeamPve policies. The damage-rate and armour ratio rules
// also apply to ordinary teams carrying the implemented fire/armour levels;
// unrelated TeamPve triggers remain mode-specific.
func (f *fight) teamPveDamageRate(side int, base, fix int64) int64 {
	n := f.attr(side, base)
	if !f.teamPve && f.attr(side, 135) == 0 && f.attr(side, 136) == 0 {
		return n
	}
	// Signed base rates remain signed; no floating point overflow is possible
	// after bounding the configuration correction to 1000 units.
	return n * (1000 + 100*clamp(f.attr(side, fix), 0, 1000)) / 1000
}
func (f *fight) teamPveArmourDamage(side, target int, n int64) int64 {
	if !f.teamPve && f.attr(side, 135) == 0 && f.attr(target, 136) == 0 {
		return n
	}
	fire := clamp(f.attr(side, 126)+f.attr(side, 135), 0, 100000)
	armour := clamp(f.attr(target, 127)+f.attr(target, 136), 0, 100000)
	armour = armour * (1000 - clamp(f.attr(side, 128), 0, 1000)) / 1000
	return teamPveRatio(n, 1000+fire, 1000+armour)
}
func (f *fight) teamPveChongMing(side, target int, id int64, depth int) {
	if !f.teamPve || depth > 12 || f.f[target].hp <= 0 {
		return
	}
	chance := clamp(f.attr(side, 117)-f.attr(target, 142), 0, 1000)
	if chance == 0 || f.rng.Int63n(1000) >= chance {
		return
	}
	n := scale(f.teamPveAttack(side), clamp(f.attr(side, 118), 0, 100000))
	if n <= 0 {
		return
	}
	n = teamPveRatio(n, 1000, 1000+100*clamp(f.attr(target, 134), 0, 1000))
	f.damage(target, id, f.teamPveArmourDamage(side, target, n), depth)
}
func (f *fight) teamPveIgnoredStrategy(side int, id int64) bool {
	if !f.teamPve {
		return false
	}
	strategy := false
	for _, row := range f.cfg.Tables["Ploy"] {
		for _, raw := range row.A("fight_skill") {
			if gameconfig.Number(raw) == id {
				strategy = true
				break
			}
		}
		if strategy {
			break
		}
	}
	if !strategy {
		for _, row := range f.cfg.Tables["MythSkillEffect"] {
			if row.N("fight_skill") == id {
				strategy = true
				break
			}
		}
	}
	if !strategy {
		return false
	}
	rate := clamp(f.attr(1-side, 155)-f.attr(side, 156), 0, 1000)
	if rate == 0 || f.rng.Int63n(1000) >= rate {
		return false
	}
	f.report.Items = append(f.report.Items, []any{1, 1 - side, side, int64(50002), int64(0)})
	return true
}

func teamPveRatio(n, numerator, denominator int64) int64 {
	if n <= 0 || numerator <= 0 || denominator <= 0 {
		return 0
	}
	var value big.Int
	value.Mul(big.NewInt(n), big.NewInt(numerator))
	value.Quo(&value, big.NewInt(denominator))
	cap := big.NewInt(1000000000000000)
	if value.Cmp(cap) > 0 {
		return cap.Int64()
	}
	return value.Int64()
}

func (f *fight) teamPveAttack(side int) int64 {
	n := f.f[side].team.Attack
	if !f.teamPve {
		return n
	}
	return scale(n, 1000+clamp(f.attr(side, 101), -900, 100000))
}
