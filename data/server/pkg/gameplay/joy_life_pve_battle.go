package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

type JoyLifeNPC struct {
	ID     int64 `json:"id" msgpack:"id"`
	NPCID  int64 `json:"npcId" msgpack:"npcId"`
	MaxHP  int64 `json:"maxHp" msgpack:"maxHp"`
	Attack int64 `json:"attack" msgpack:"attack"`
}
type JoyLifeHit struct {
	Anger int64 `json:"anger" msgpack:"anger"`
	ID    int64 `json:"id" msgpack:"id"`
	HP    int64 `json:"curHp" msgpack:"curHp"`
	Harm  int64 `json:"harmValue" msgpack:"harmValue"`
	Suck  int64 `json:"suckHp" msgpack:"suckHp"`
	Dodge bool  `json:"dodge" msgpack:"dodge"`
	Crit  bool  `json:"crit" msgpack:"crit"`
	Stun  bool  `json:"stun" msgpack:"stun"`
}
type JoyLifeFrame struct {
	Num          int64        `json:"battleNum" msgpack:"battleNum"`
	Time         int64        `json:"atkTime" msgpack:"atkTime"`
	AttackerType int64        `json:"attackerType" msgpack:"attackerType"`
	Attacker     JoyLifeHit   `json:"attacker" msgpack:"attacker"`
	Defenders    []JoyLifeHit `json:"defenderList" msgpack:"defenderList"`
	Skill        int64        `json:"skillId" msgpack:"skillId"`
	Winner       int64        `json:"winner" msgpack:"winner"`
	Back         bool         `json:"backAtk" msgpack:"backAtk"`
	Anger        int64        `json:"anger" msgpack:"anger"`
}
type JoyLifeBattlePoint struct {
	PlayerHP, Anger, NextActor int64
	EnemyHP                    []int64
}
type JoyLifeFight struct {
	Mission, Event, X, Y, PlayerID, Attack, Started, BranchFloor, Selected int64
	NPCs                                                                   []JoyLifeNPC
	Frames                                                                 []JoyLifeFrame
	Points                                                                 []JoyLifeBattlePoint
	Won, Claimed                                                           bool
}

func joyLifePointCopy(p JoyLifeBattlePoint) JoyLifeBattlePoint {
	p.EnemyHP = append([]int64(nil), p.EnemyHP...)
	return p
}
func (f *JoyLifeFight) compute(point JoyLifeBattlePoint, from int64, skill bool) {
	if from < 1 {
		return
	}
	f.Frames = f.Frames[:from-1]
	f.Points = f.Points[:from-1]
	f.Won = false
	for len(f.Frames) < 300 && point.PlayerHP > 0 {
		alive := int64(0)
		for _, hp := range point.EnemyHP {
			if hp > 0 {
				alive++
			}
		}
		if alive == 0 {
			f.Won = true
			break
		}
		actor := point.NextActor % int64(len(f.NPCs)+1)
		if skill {
			actor = 0
		}
		if actor > 0 && point.EnemyHP[actor-1] <= 0 {
			point.NextActor++
			continue
		}
		f.Points = append(f.Points, joyLifePointCopy(point))
		if !skill {
			point.NextActor++
		}
		frame := JoyLifeFrame{Num: int64(len(f.Frames)) + 1, AttackerType: 1, Defenders: []JoyLifeHit{}}
		// Local playback pacing leaves time for original asynchronous Spine wind-up.
		frame.Time = f.Started + frame.Num*2000
		if actor == 0 {
			target := f.Selected - 1
			if target < 0 || int(target) >= len(point.EnemyHP) || point.EnemyHP[target] <= 0 {
				for i, hp := range point.EnemyHP {
					if hp > 0 {
						target = int64(i)
						break
					}
				}
			}
			targets := []int64{target}
			damage := f.Attack
			if skill {
				targets = []int64{}
				for i, hp := range point.EnemyHP {
					if hp > 0 {
						targets = append(targets, int64(i))
					}
				}
				damage *= 2
				point.Anger -= 100
				frame.Skill = 1
				skill = false
			} else {
				point.Anger = min(int64(100), point.Anger+20)
			}
			for _, i := range targets {
				loss := min(point.EnemyHP[i], damage)
				point.EnemyHP[i] -= loss
				frame.Defenders = append(frame.Defenders, JoyLifeHit{ID: f.NPCs[i].ID, HP: point.EnemyHP[i], Harm: loss})
			}
			frame.Attacker = JoyLifeHit{ID: f.PlayerID, HP: point.PlayerHP}
		} else {
			npc := f.NPCs[actor-1]
			loss := min(point.PlayerHP, npc.Attack)
			point.PlayerHP -= loss
			frame.AttackerType = 2
			frame.Attacker = JoyLifeHit{ID: npc.ID, HP: point.EnemyHP[actor-1]}
			frame.Defenders = append(frame.Defenders, JoyLifeHit{ID: f.PlayerID, HP: point.PlayerHP, Harm: loss})
		}
		frame.Anger = point.Anger
		if frame.AttackerType == 1 {
			frame.Attacker.Anger = point.Anger
		}
		alive = 0
		for _, hp := range point.EnemyHP {
			if hp > 0 {
				alive++
			}
		}
		if alive == 0 {
			frame.Winner = 1
			f.Won = true
		} else if point.PlayerHP <= 0 {
			frame.Winner = 2
		}
		f.Frames = append(f.Frames, frame)
		if frame.Winner > 0 {
			break
		}
	}
	f.preparePlayback()
}

func (f *JoyLifeFight) preparePlayback() {
	if len(f.Frames) > 0 && f.Frames[len(f.Frames)-1].AttackerType == 0 {
		f.Frames = f.Frames[:len(f.Frames)-1]
	}
	for i := range f.Frames {
		f.Frames[i].Time = f.Started + f.Frames[i].Num*2000
	}
	if len(f.Frames) > 0 {
		last := f.Frames[len(f.Frames)-1]
		if last.Winner == 0 {
			last.Winner = 2
		}
		// A terminal time marker has no attack or state effect. The original client
		// ignores attackerType 0 and uses the final winner; without a later time slot
		// resultUpdate can finish while the final attack is still awaiting its wind-up.
		f.Frames = append(f.Frames, JoyLifeFrame{Num: last.Num + 1, Time: last.Time + 2000, Winner: last.Winner, Defenders: []JoyLifeHit{}})
	}
}
func (e *Engine) joyLifeStartFight(actor *storage.Role, p *JoyLifePractice, m *JoyLifeMission, g *JoyLifeGrid) (any, error) {
	v := joyLifePVE(p)
	if old := v.Battle; old != nil && !old.Claimed && old.Mission == m.MissionID && old.X == g.X && old.Y == g.Y && old.Won {
		old.preparePlayback()
		return map[string]any{"missionInfo": m, "npcObjectList": old.NPCs, "battleResultList": old.Frames}, nil
	}
	energy, err := e.joyLifeEnergy(actor, p)
	if err != nil {
		return nil, err
	}
	if err = Spend(actor, joyLifeEnergyItem, 1); err != nil {
		return nil, err
	}
	row := e.joyLifeConfig("JoylifeMissionEvent", "id", g.EventID)
	if row == nil {
		return nil, Deny("battle event missing")
	}
	prop, _ := e.joyLifeProperty(p)
	f := &JoyLifeFight{Mission: m.MissionID, Event: g.EventID, X: g.X, Y: g.Y, PlayerID: actor.ID, Attack: prop["attack"].(int64), Started: e.joyLifeNowMS(), Selected: 1, NPCs: []JoyLifeNPC{}, Frames: []JoyLifeFrame{}, Points: []JoyLifeBattlePoint{}}
	point := JoyLifeBattlePoint{PlayerHP: prop["hp"].(int64), EnemyHP: []int64{}}
	for _, raw := range strings.Split(fmt.Sprint(row["eventParameter"]), "|") {
		id, _ := strconv.ParseInt(raw, 10, 64)
		cfg := e.joyLifeConfig("JoylifeMissionNpc", "id", id)
		if cfg == nil {
			return nil, Deny("battle NPC missing")
		}
		var hp, atk int64
		for _, pair := range joyLifePairs(fmt.Sprint(cfg["attribute"]), "|", "=") {
			if pair[0] == 1 {
				hp = pair[1]
			}
			if pair[0] == 2 {
				atk = pair[1]
			}
		}
		if hp <= 0 || atk <= 0 {
			return nil, Deny("invalid NPC combat attributes")
		}
		f.NPCs = append(f.NPCs, JoyLifeNPC{ID: int64(len(f.NPCs)) + 1, NPCID: id, MaxHP: hp, Attack: atk})
		point.EnemyHP = append(point.EnemyHP, hp)
	}
	if len(f.NPCs) == 0 || len(f.NPCs) > 20 {
		return nil, Deny("invalid NPC count")
	}
	f.compute(point, 1, false)
	v.Battle = f
	if err = writePrivate(actor, "joy-life:energy:v1", energy); err != nil {
		return nil, err
	}
	return map[string]any{"missionInfo": m, "npcObjectList": f.NPCs, "battleResultList": f.Frames}, nil
}
func (e *Engine) JoyLifeBattleBranch(actor *storage.Role, op string, activityID, num, id int64) (any, error) {
	if activityID != JoyLifeActivityID || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("battle outside active period")
	}
	p, err := e.joyLifePractice(actor)
	if err != nil {
		return nil, err
	}
	f := joyLifePVE(p).Battle
	if f == nil || f.Claimed || num <= f.BranchFloor || num < 1 || num > int64(len(f.Points)) {
		return nil, Deny("stale battle branch")
	}
	point := joyLifePointCopy(f.Points[num-1])
	if point.PlayerHP <= 0 {
		return nil, Deny("player already defeated")
	}
	if id > 0 {
		valid := false
		for i, npc := range f.NPCs {
			if npc.ID == id && point.EnemyHP[i] > 0 {
				valid = true
			}
		}
		if !valid {
			return nil, Deny("invalid living target")
		}
		f.Selected = id
	}
	skill := op == "battleOpenSkill"
	if skill {
		if joyLifeForge(p).Equipped[12] == nil || point.Anger < 100 {
			return nil, Deny("battle skill unavailable")
		}
	} else if op != "battleNpcSelect" || id <= 0 {
		return nil, Deny("invalid branch operation")
	}
	f.compute(point, num, skill)
	f.BranchFloor = num
	return map[string]any{"battleResultList": f.Frames[num-1:]}, writePrivate(actor, joyLifeStateKey, p)
}
