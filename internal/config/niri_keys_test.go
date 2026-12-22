package config

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sblinch/kdl-go"
	"github.com/sblinch/kdl-go/document"
)

// TestNiriKeysLoadAndUnappliedOnesWarn: a config that uses every key Niri
// 26.04 has must load, and each key the compositor does not apply must be
// named. Applying a key takes it off this list.
func TestNiriKeysLoadAndUnappliedOnesWarn(t *testing.T) {
	cfg, err := Load("testdata/niri-all-keys.kdl")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"clipboard.disable-primary",
		"cursor.hide-after-inactive-ms",
		"cursor.hide-when-typing",
		"input.disable-power-key-handling",
		"input.focus-follows-mouse",
		"input.keyboard.numlock",
		"input.keyboard.track-layout",
		"input.tablet.calibration-matrix",
		"input.tablet.left-handed",
		"input.touch.calibration-matrix",
		"input.warp-mouse-to-focus",
		"layer-rule.background-effect.noise",
		"layer-rule.background-effect.saturation",
		"layer-rule.popups.background-effect.noise",
		"layer-rule.popups.background-effect.saturation",
		"layout.border.active-gradient",
		"layout.border.inactive-gradient",
		"layout.border.urgent-gradient",
		"layout.focus-ring.active-gradient",
		"layout.focus-ring.inactive-gradient",
		"layout.focus-ring.urgent-gradient",
		"layout.tab-indicator.active-gradient",
		"layout.tab-indicator.inactive-gradient",
		"layout.tab-indicator.urgent-gradient",
		"output.layout.empty-workspace-above-first",
		"output.layout.insert-hint",
		"workspace.layout.default-column-width {}",
		"window-rule.background-effect.noise",
		"window-rule.background-effect.saturation",
		"window-rule.border.active-gradient",
		"window-rule.focus-ring.active-gradient",
		"window-rule.popups.background-effect.noise",
		"window-rule.popups.background-effect.saturation",
		"window-rule.tab-indicator.active-gradient",
	}
	got := slices.Sorted(slices.Values(cfg.Warnings))
	for _, key := range want {
		if !slices.Contains(got, key) {
			t.Errorf("%s is not applied and nothing says so", key)
		}
	}
	for _, key := range got {
		if !slices.Contains(want, key) {
			t.Errorf("unexpected warning %q", key)
		}
	}
	if !slices.Equal(cfg.UnappliedActions, []string{"suspend"}) {
		t.Errorf("unapplied actions = %q, want suspend only", cfg.UnappliedActions)
	}
}

// TestUnknownNodesAndPropertiesFailEverywhere puts a node and a property Niri
// does not know on every node of that config in turn. Niri rejects each one;
// accepting it would hide a typo.
func TestUnknownNodesAndPropertiesFailEverywhere(t *testing.T) {
	src, err := os.ReadFile("testdata/niri-all-keys.kdl")
	if err != nil {
		t.Fatal(err)
	}
	parse := func(text string) *document.Document {
		doc, err := kdl.Parse(strings.NewReader(text))
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	doc := parse(string(src))
	unknown := parse("frobnicate frobnicate=true").Nodes[0]
	property := unknown.Properties["frobnicate"]
	unknown.Properties = nil

	var walk func(path string, node *document.Node)
	walk = func(path string, node *document.Node) {
		path = strings.TrimPrefix(path+"."+nodeName(node), ".")
		children, properties := node.Children, node.Properties

		node.Children = append(slices.Clone(children), unknown)
		if _, err := decode("keys.kdl", doc.Nodes); err == nil {
			t.Errorf("%s accepts an unknown node", path)
		}
		node.Children = children

		node.Properties = document.Properties{"frobnicate": property}
		for key, value := range properties {
			node.Properties[key] = value
		}
		if _, err := decode("keys.kdl", doc.Nodes); err == nil {
			t.Errorf("%s accepts an unknown property", path)
		}
		node.Properties = properties

		for _, child := range children {
			walk(path, child)
		}
	}
	for _, node := range doc.Nodes {
		walk("", node)
	}
}

// TestUnappliedSettingsAreStillChecked: a value Niri rejects fails even where
// the setting is not applied, and a setting turned off asks for nothing.
func TestUnappliedSettingsAreStillChecked(t *testing.T) {
	for _, src := range []string{
		`input { keyboard { track-layout "output"; }; }`,
		`input { keyboard { numlock "yes"; }; }`,
		`input { focus-follows-mouse max-scroll-amount="10"; }`,
		`input { focus-follows-mouse max-scroll-amount=10; }`,
		`input { warp-mouse-to-focus mode="center"; }`,
		`input { disable-power-key-handling 1; }`,
		`cursor { hide-after-inactive-ms -1; }`,
		`cursor { hide-when-typing 1; }`,
		`clipboard { disable-primary 1; }`,
		`layout { default-column-width { proportion 0.5; fixed 400; }; }`,
		`binds { Mod+T { suspend 1; }; }`,
		`binds { Mod+T { change-vt 2; }; }`,
	} {
		if _, err := Parse("bad.kdl", []byte(src)); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
	cfg, err := Parse("off.kdl", []byte(`
input { keyboard { numlock false; track-layout "global"; }; disable-power-key-handling false; }
cursor { hide-when-typing false; }
clipboard { disable-primary false; }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("settings left at their defaults warn: %v", cfg.Warnings)
	}
}
