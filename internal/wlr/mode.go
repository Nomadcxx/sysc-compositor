package wlr

import (
	"maps"
	"slices"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
)

// leaveModeBinding is Escape in a mode that does not bind it, so that no mode
// is without a way out.
var leaveModeBinding = bind.Binding{
	Chord:   bind.Chord{Trigger: bind.TriggerKey, Key: "Escape"},
	Actions: []bind.Action{{Name: bind.ActionSwitchMode, Mode: bind.DefaultMode}},
}

// configureBinds takes the general binds and the modes. A mode that is on
// stays on if the new config still has it.
func (c *Compositor) configureBinds(opts Options) {
	resolve := func(binds []bind.Binding) []bind.Binding {
		binds = slices.Clone(binds)
		for i := range binds {
			binds[i].Chord = binds[i].Chord.ResolveMod(c.modKey)
		}
		return binds
	}
	c.bindings = resolve(opts.Binds)
	general := slices.DeleteFunc(slices.Clone(c.bindings), func(b bind.Binding) bool { return !b.AllModes })
	c.modeBindings = maps.Clone(opts.Modes)
	for name, binds := range c.modeBindings {
		// The first match wins, so a mode's own bind goes before a general one.
		c.modeBindings[name] = append(resolve(binds), general...)
	}
	if _, ok := c.modeBindings[c.mode]; !ok {
		c.mode = ""
	}
}

// modeBinds is the binds of the mode that is on. A locked session has only
// the general ones.
func (c *Compositor) modeBinds() []bind.Binding {
	if c.mode == "" || c.sessionLocked {
		return c.bindings
	}
	return c.modeBindings[c.mode]
}

// SwitchMode turns a key mode on, or with bind.DefaultMode goes back to the
// general binds.
func (c *Compositor) SwitchMode(name string) bool {
	if name == bind.DefaultMode {
		c.mode = ""
		return true
	}
	if _, ok := c.modeBindings[name]; !ok {
		return false
	}
	c.mode = name
	return true
}
