package config

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sblinch/kdl-go/document"
)

// Scratchpad is a named scratchpad: the windows toggle-scratchpad takes into
// it, and the command it runs when there is none.
type Scratchpad struct {
	Name    string
	Windows []RuleMatch
	Spawn   []string
	SpawnSh string
}

// Matches reports whether any match line takes the window.
func (s Scratchpad) Matches(appID, title string, state WindowState) bool {
	return slices.ContainsFunc(s.Windows, func(m RuleMatch) bool { return m.matches(appID, title, state) })
}

func (c *Config) scratchpad(node *document.Node) error {
	args, err := leadingStrings(node, 1, 1)
	if err != nil || args[0] == "" || len(node.Properties) != 0 {
		return errors.New("scratchpad takes one non-empty name")
	}
	pad := Scratchpad{Name: args[0]}
	if slices.ContainsFunc(c.Scratchpads, func(other Scratchpad) bool { return other.Name == pad.Name }) {
		return fmt.Errorf("scratchpad %q is there twice", pad.Name)
	}
	for _, child := range node.Children {
		name := nodeName(child)
		switch name {
		case "match":
			match, err := parseWindowMatch(child)
			if err != nil {
				return fmt.Errorf("scratchpad %q: %w", pad.Name, err)
			}
			pad.Windows = append(pad.Windows, match)
		case "spawn", "spawn-sh":
			if pad.Spawn != nil || pad.SpawnSh != "" {
				return fmt.Errorf("scratchpad %q takes one command", pad.Name)
			}
			most := 1
			if name == "spawn" {
				most = -1
			}
			command, err := stringArgs(child, 1, most)
			if err != nil {
				return fmt.Errorf("scratchpad %q: %s: %w", pad.Name, name, err)
			}
			if name == "spawn" {
				pad.Spawn = command
			} else {
				pad.SpawnSh = command[0]
			}
		default:
			return fmt.Errorf("scratchpad %q: unexpected node `%s`", pad.Name, name)
		}
	}
	c.Scratchpads = append(c.Scratchpads, pad)
	return nil
}
