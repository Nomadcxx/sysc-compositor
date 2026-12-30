package bind

import (
	"fmt"
	"strconv"
	"strings"
)

// VirtualOutput is what create-virtual-output asks for. remove-virtual-output
// uses the name alone. Refresh is in Hz; zero is 60.
type VirtualOutput struct {
	Name          string
	Width, Height int
	Refresh       float64
}

// Validate checks a request from any source: config, command line or socket.
func (v VirtualOutput) Validate() error {
	if err := v.validateName(); err != nil {
		return err
	}
	if v.Width < 1 || v.Width > 16384 || v.Height < 1 || v.Height > 16384 {
		return fmt.Errorf("invalid virtual output size %dx%d", v.Width, v.Height)
	}
	if v.Refresh != 0 && !(v.Refresh >= 1 && v.Refresh <= 1000) {
		return fmt.Errorf("invalid virtual output refresh rate %g", v.Refresh)
	}
	return nil
}

func (v VirtualOutput) validateName() error {
	invalid := func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.", r))
	}
	if v.Name == "" || len(v.Name) > 64 || strings.ContainsFunc(v.Name, invalid) {
		return fmt.Errorf("invalid virtual output name %q: use letters, digits, `-`, `_` and `.`", v.Name)
	}
	return nil
}

// ParseVirtualOutput reads NAME WIDTH HEIGHT.
func ParseVirtualOutput(args []string) (VirtualOutput, error) {
	if len(args) != 3 {
		return VirtualOutput{}, fmt.Errorf("takes a name, a width and a height")
	}
	v := VirtualOutput{Name: args[0]}
	var err error
	if v.Width, err = strconv.Atoi(args[1]); err != nil {
		return VirtualOutput{}, fmt.Errorf("invalid width %q", args[1])
	}
	if v.Height, err = strconv.Atoi(args[2]); err != nil {
		return VirtualOutput{}, fmt.Errorf("invalid height %q", args[2])
	}
	return v, v.Validate()
}

// ParseVirtualOutputName reads NAME.
func ParseVirtualOutputName(args []string) (VirtualOutput, error) {
	if len(args) != 1 {
		return VirtualOutput{}, fmt.Errorf("takes one name")
	}
	v := VirtualOutput{Name: args[0]}
	return v, v.validateName()
}
