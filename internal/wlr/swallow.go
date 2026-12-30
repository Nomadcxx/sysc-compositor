package wlr

import (
	"bytes"
	"os"
	"strconv"

	"github.com/Nomadcxx/sysc-compositor/internal/config"
)

// maxProcessDepth bounds the walk from an app up to its terminal.
const maxProcessDepth = 32

// processParent is the parent of a process, or 0.
func processParent(pid int) int {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	// The name before it, in brackets, can hold anything.
	fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	if len(fields) < 2 {
		return 0
	}
	parent, _ := strconv.Atoi(string(fields[1]))
	return parent
}

// terminalOf is the terminal window whose place a new window takes: the nearest
// one it was started from, and the last used where that process has several.
// Dialogs, floating windows and those a rule sends elsewhere take no place.
func (c *Compositor) terminalOf(view *toplevelView, rules config.WindowRuleResult) *toplevelView {
	if rules.IsTerminal() || !rules.Swallows() || rules.OpenOnOutput != nil || rules.OpenOnWorkspace != nil ||
		rules.OpensFloating(view.toplevel.parent != nil,
			int(view.toplevel.current.min_height), int(view.toplevel.current.max_height)) {
		return nil
	}
	terminals := map[int]*toplevelView{}
	for _, other := range c.views {
		if other == view || !other.mapped || other.toplevel == nil || !other.appearance.IsTerminal() || c.model.IsHidden(other.id) {
			continue
		}
		pid := c.viewPID(other)
		if best := terminals[pid]; pid > 0 && (best == nil || other.touched > best.touched) {
			terminals[pid] = other
		}
	}
	if len(terminals) == 0 {
		return nil
	}
	pid := c.viewPID(view)
	for range maxProcessDepth {
		if pid = c.processParent(pid); pid <= 1 {
			return nil
		}
		if terminal := terminals[pid]; terminal != nil {
			return terminal
		}
	}
	return nil
}

// visibleView is the window in the place of a swallowed one, else view.
func (c *Compositor) visibleView(view *toplevelView) *toplevelView {
	if c.model == nil || view == nil {
		return view
	}
	if by := c.model.SwallowedBy(view.id); by != 0 {
		for _, other := range c.views {
			if other.id == by {
				return other
			}
		}
	}
	return view
}
