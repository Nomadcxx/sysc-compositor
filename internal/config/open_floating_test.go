package config

import "testing"

// TestOpensFloatingFollowsNiri: Niri's compute_open_floating. A rule decides
// first, then a parent, then a fixed height with the rule's limits applied.
func TestOpensFloatingFollowsNiri(t *testing.T) {
	yes, no := true, false
	limit := func(v int) *int { return &v }
	for _, tc := range []struct {
		name                 string
		rules                WindowRuleResult
		parent               bool
		minHeight, maxHeight int
		want                 bool
	}{
		{name: "plain"},
		{name: "parent", parent: true, want: true},
		{name: "parent, rule false", rules: WindowRuleResult{OpenFloating: &no}, parent: true},
		{name: "rule true", rules: WindowRuleResult{OpenFloating: &yes}, want: true},
		{name: "fixed height", minHeight: 300, maxHeight: 300, want: true},
		{name: "fixed height, rule false", rules: WindowRuleResult{OpenFloating: &no}, minHeight: 300, maxHeight: 300},
		{name: "resizable", minHeight: 300, maxHeight: 400},
		{name: "minimum only", minHeight: 300},
		{name: "fixed by rules", rules: WindowRuleResult{MinHeight: limit(200), MaxHeight: limit(200)}, want: true},
		{name: "a rule lowers the maximum", rules: WindowRuleResult{MaxHeight: limit(300)}, minHeight: 300, maxHeight: 500, want: true},
		{name: "a rule raises the minimum", rules: WindowRuleResult{MinHeight: limit(350)}, minHeight: 300, maxHeight: 300},
	} {
		if got := tc.rules.OpensFloating(tc.parent, tc.minHeight, tc.maxHeight); got != tc.want {
			t.Errorf("%s: OpensFloating = %t, want %t", tc.name, got, tc.want)
		}
	}
}
