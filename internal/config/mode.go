package config

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Nomadcxx/sysc-compositor/internal/bind"
	"github.com/sblinch/kdl-go/document"
)

// mode adds a section's binds to the key mode it names. A bind replaces the
// one an earlier section gave the same keys.
func (c *Config) mode(node *document.Node) error {
	args, err := leadingStrings(node, 1, 1)
	if err != nil || args[0] == "" || len(node.Properties) != 0 {
		return errors.New("mode takes one non-empty name")
	}
	name := args[0]
	if name == bind.DefaultMode {
		return fmt.Errorf("%q is the mode of the binds section", name)
	}
	section, err := parseBinds(node.Children)
	if err != nil {
		return fmt.Errorf("mode %q: %w", name, err)
	}
	for _, binding := range section.binds {
		if binding.AllModes {
			return fmt.Errorf("mode %q: `all-modes` belongs in the binds section", name)
		}
	}
	if c.Modes == nil {
		c.Modes = map[string][]Binding{}
	}
	kept := slices.DeleteFunc(c.Modes[name], func(b Binding) bool {
		_, replaced := section.chords[b.Chord]
		return replaced
	})
	c.Modes[name] = append(kept, section.binds...)
	for _, key := range section.niri {
		c.NiriCommandBinds = append(c.NiriCommandBinds, fmt.Sprintf("%s in mode %q", key, name))
	}
	return nil
}

// checkModes reports a switch-mode to a mode that no section declares.
func (c *Config) checkModes() error {
	check := func(binds []Binding) error {
		for _, binding := range binds {
			for _, action := range binding.Actions {
				if action.Name != bind.ActionSwitchMode || action.Mode == bind.DefaultMode {
					continue
				}
				if _, ok := c.Modes[action.Mode]; !ok {
					return fmt.Errorf("%s: there is no mode %q", action.Name, action.Mode)
				}
			}
		}
		return nil
	}
	if err := check(c.Binds); err != nil {
		return err
	}
	for _, binds := range c.Modes {
		if err := check(binds); err != nil {
			return err
		}
	}
	return nil
}
