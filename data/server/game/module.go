package game

import (
	"shiguang/game/message"
	"shiguang/game/modules/battle"
	"shiguang/game/modules/decorate"
	"shiguang/game/modules/giant"
	"shiguang/game/modules/house"
	"shiguang/game/modules/progression"
	"shiguang/game/modules/role"
	"shiguang/game/modules/task"
	"shiguang/game/modules/user"
)

type Module interface {
	Name() string
	RegisterHandlers(*message.Registry)
}
type ModuleManager struct {
	Registry *message.Registry
	Modules  []Module
}

func New(c *message.Context) *ModuleManager {
	m := &ModuleManager{Registry: message.NewRegistry(), Modules: []Module{&user.Module{Context: c}, &role.Module{Context: c}, &decorate.Module{Context: c}}}
	if c.Engine != nil {
		m.Modules = append(m.Modules, &task.Module{Context: c}, &progression.Module{Context: c}, &house.Module{Context: c}, &giant.Module{Context: c}, &battle.Module{Context: c})
	}
	m.Registry.DrainPushes = c.Drain
	m.Registry.PollChanges = c.PollChanges
	m.Registry.PollRealtime = c.PollRealtime
	m.Registry.ProjectFrame = c.ProjectSixCampFrame
	m.Registry.BroadcastResult = c.BroadcastResult
	for _, module := range m.Modules {
		module.RegisterHandlers(m.Registry)
	}
	return m
}
