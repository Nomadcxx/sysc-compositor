package wlr

import (
	"fmt"
	"os"
	"time"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/wm"
)

// scratchpadLaunchWait is how long a second toggle waits for the window of the
// command the first one ran, instead of running it again.
const scratchpadLaunchWait = 5 * time.Second

// scratchpadClaimWait is how long a command has to open its window.
const scratchpadClaimWait = 30 * time.Second

// MoveWindowToScratchpad hides the window, or the active one, in a scratchpad:
// the unnamed one when name is empty.
func (c *Compositor) MoveWindowToScratchpad(id *uint64, name string) bool {
	windowID, ok := c.windowActionID(id)
	return ok && c.scratchpadAction(windowID, func(m *wm.Model) bool { return m.MoveToScratchpad(windowID, name) })
}

// ToggleScratchpad shows or hides a scratchpad. A named one without a window
// takes the first that its config matches, or runs its command.
func (c *Compositor) ToggleScratchpad(name string) bool {
	if c.scratchpadAction(0, func(m *wm.Model) bool { return m.ToggleScratchpad(name) }) {
		delete(c.scratchpadLaunches, name)
		return true
	}
	for _, pad := range c.scratchpads {
		if pad.Name != name {
			continue
		}
		for _, view := range c.views {
			if view.mapped && c.scratchpadTakes(pad, view) {
				return c.showInScratchpad(view, name)
			}
		}
		c.launchScratchpad(pad)
	}
	return false
}

// scratchpadAction applies a change of the scratchpads. A window that goes in
// leaves fullscreen first, which its client has to hear.
func (c *Compositor) scratchpadAction(goesIn uint64, change func(*wm.Model) bool) bool {
	if c.model == nil {
		return false
	}
	if goesIn != 0 {
		c.SetFullscreen(goesIn, false)
	}
	if !change(c.model) {
		return false
	}
	c.applyWorkspaceModel()
	c.activateWorkspaceFocus()
	c.reapplyWindowRules() // for rules that match on floating
	c.notifyWindowStateChanged()
	return true
}

func (c *Compositor) scratchpadTakes(pad config.Scratchpad, view *toplevelView) bool {
	return pad.Matches(cString(view.toplevel.app_id), cString(view.toplevel.title), c.unmappedRuleState(view.traits))
}

func (c *Compositor) showInScratchpad(view *toplevelView, name string) bool {
	return c.scratchpadAction(view.id, func(m *wm.Model) bool { return m.ShowInScratchpad(view.id, name) })
}

func (c *Compositor) launchScratchpad(pad config.Scratchpad) {
	if time.Since(c.scratchpadLaunches[pad.Name]) < scratchpadLaunchWait {
		return
	}
	var err error
	switch {
	case pad.Spawn != nil && c.spawn != nil:
		err = c.spawn(pad.Spawn)
	case pad.SpawnSh != "" && c.spawnSh != nil:
		err = c.spawnSh(pad.SpawnSh)
	default:
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "sysc-compositor: scratchpad %s: %v\n", pad.Name, err)
		return
	}
	if c.scratchpadLaunches == nil {
		c.scratchpadLaunches = map[string]time.Time{}
	}
	c.scratchpadLaunches[pad.Name] = time.Now()
}

// claimLaunchedWindow puts a window in the scratchpad whose command is waiting
// for it, once it opens or takes the name that matches. Windows that open on
// their own stay where they are.
func (c *Compositor) claimLaunchedWindow(view *toplevelView) {
	if !view.mapped || len(c.scratchpadLaunches) == 0 {
		return
	}
	for _, pad := range c.scratchpads {
		if time.Since(c.scratchpadLaunches[pad.Name]) < scratchpadClaimWait && c.scratchpadTakes(pad, view) {
			delete(c.scratchpadLaunches, pad.Name)
			c.showInScratchpad(view, pad.Name)
			return
		}
	}
}
