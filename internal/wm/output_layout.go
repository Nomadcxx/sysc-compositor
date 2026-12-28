package wm

import (
	"github.com/Nomadcxx/sysc-compositor/internal/config"
	"github.com/Nomadcxx/sysc-compositor/internal/layout"
	"math"
)

func (m *Model) SetOutputLayout(name string, override *WorkspaceLayout) {
	if output := m.outputs[name]; output != nil {
		output.layout = override
		for _, workspace := range output.workspaces {
			m.applyWorkspaceLayout(output, workspace)
		}
		m.reconcile(output)
	}
}

// keepsEmptyAboveFirst reports whether out keeps an empty workspace above its
// first one: its own setting, else the config-wide one.
func (m *Model) keepsEmptyAboveFirst(out *outputState) bool {
	if out.layout != nil && out.layout.EmptyWorkspaceAboveFirst != nil {
		return *out.layout.EmptyWorkspaceAboveFirst
	}
	return m.emptyWorkspaceAboveFirst
}

// SetWindowsChooseWidth sets whether new windows open at their own width on
// the workspaces that have no default column width of their own.
func (m *Model) SetWindowsChooseWidth(on bool) { m.windowsChooseWidth = on }

// WorkspaceScrolls reports whether a workspace is in the scrolling mode, where
// each column has a width of its own.
func (m *Model) WorkspaceScrolls(workspaceID uint64) bool {
	workspace := m.workspaceByID(workspaceID)
	return workspace == nil || workspace.strip.Mode() == layout.ModeScrolling
}

// WindowsChooseWidth reports whether a new window opens at its own width on a
// workspace, Niri's empty default-column-width.
func (m *Model) WindowsChooseWidth(workspaceID uint64) bool {
	if override := m.workspaceLayout(m.workspaceByID(workspaceID)); override != nil && override.setsColumnWidth() {
		return override.WindowsChooseWidth
	}
	return m.windowsChooseWidth
}

func (l *WorkspaceLayout) setsColumnWidth() bool {
	return l.FixedColumnWidth != nil || l.ColumnWidthProportion != nil || l.WindowsChooseWidth
}

func (base *WorkspaceLayout) merged(over *WorkspaceLayout) *WorkspaceLayout {
	if base == nil {
		return over
	}
	if over == nil {
		return base
	}
	result := *base
	if over.Gaps != nil {
		result.Gaps = over.Gaps
	}
	if over.setsColumnWidth() {
		result.FixedColumnWidth, result.ColumnWidthProportion = over.FixedColumnWidth, over.ColumnWidthProportion
		result.WindowsChooseWidth = over.WindowsChooseWidth
	}
	if over.PresetColumnWidths != nil {
		result.PresetColumnWidths = over.PresetColumnWidths
	}
	if over.PresetWindowHeights != nil {
		result.PresetWindowHeights = over.PresetWindowHeights
	}
	if over.DefaultColumnDisplay != nil {
		result.DefaultColumnDisplay = over.DefaultColumnDisplay
	}
	if over.CenterFocusedColumn != nil {
		result.CenterFocusedColumn = over.CenterFocusedColumn
	}
	if over.AlwaysCenterSingleColumn != nil {
		result.AlwaysCenterSingleColumn = over.AlwaysCenterSingleColumn
	}
	if over.Mode != nil {
		result.Mode = over.Mode
	}
	if over.MasterWidth != nil {
		result.MasterWidth = over.MasterWidth
	}
	if over.Struts != nil {
		result.Struts = over.Struts
	}
	if over.TabSpace != nil {
		result.TabSpace = over.TabSpace
	}
	if base.ConfigTabIndicator != nil && over.ConfigTabIndicator != nil {
		effective := base.ConfigTabIndicator.Merged(over.TabIndicatorPart)
		space := TabSpaceFromConfig(effective)
		result.TabSpace = &space
		result.ConfigTabIndicator = &effective
	}
	return &result
}

func TabSpaceFromConfig(t config.TabIndicator) layout.TabSpace {
	if t.Off || !t.PlaceWithinColumn {
		return layout.TabSpace{}
	}
	side := map[config.TabIndicatorPosition]layout.TabSide{
		config.TabIndicatorLeft: layout.TabLeft, config.TabIndicatorRight: layout.TabRight,
		config.TabIndicatorTop: layout.TabTop, config.TabIndicatorBottom: layout.TabBottom,
	}[t.Position]
	return layout.TabSpace{Size: max(0, int(math.Round(t.Width))+int(math.Round(t.Gap))),
		Side: side, HideWhenSingle: t.HideWhenSingleTab}
}
