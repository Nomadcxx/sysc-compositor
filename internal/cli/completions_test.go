package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestCompletionWordsAreCommands: every request the scripts offer parses.
func TestCompletionWordsAreCommands(t *testing.T) {
	for _, request := range msgRequests {
		if _, err := parseMsg([]string{request}); errors.Is(err, errNotBuilt) {
			t.Errorf("msg %s is offered but unknown", request)
		}
	}
	for _, action := range outputActions {
		if _, err := parseOutputAction(action, nil); err != nil && strings.Contains(err.Error(), "unknown") {
			t.Errorf("output action %s is offered but unknown", action)
		}
	}
}

// TestCompletionScriptsComplete runs each script in its own shell.
func TestCompletionScriptsComplete(t *testing.T) {
	// The harness gets the script's path and the words of the line, the last one
	// being typed.
	harness := map[string]string{
		"bash": `source "$1"; shift; COMP_WORDS=(sysc-compositor "$@"); COMP_CWORD=$#; _sysc_compositor; printf '%s\n' "${COMPREPLY[@]}"`,
		"zsh": `compdef() { :; }; source "$1"; shift; compadd() { shift; print -l -- "$@"; }
words=(sysc-compositor "$@"); CURRENT=$#words; _sysc-compositor`,
		"fish": `source $argv[1]; complete -C (string join ' ' -- sysc-compositor $argv[2..]) | string split -f1 \t; true`,
	}
	for _, shell := range completionShells {
		t.Run(shell, func(t *testing.T) {
			binary, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s is not installed", shell)
			}
			var script, stderr bytes.Buffer
			if code := Main("sysc-compositor", []string{"completions", shell}, Env{Stdout: &script, Stderr: &stderr}); code != 0 {
				t.Fatalf("completions %s: exit %d, %s", shell, code, stderr.String())
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "script")
			if err := os.WriteFile(path, script.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, test := range []struct{ line, want, not string }{
				{"", "msg", "outputs"},
				{"msg ", "focused-window", "validate"},
				{"msg --json ", "windows", "validate"},
				{"msg action ", "focus-column-left", "outputs"},
				{"msg --json action ", "focus-column-left", "outputs"},
				{"msg output DP-1 ", "transform", "outputs"},
				{"completions ", "fish", "outputs"},
			} {
				args := map[string][]string{
					"bash": {"--norc", "-c", harness["bash"], "bash"}, "zsh": {"-f", "-c", harness["zsh"], "zsh"},
					"fish": {"--no-config", "-c", harness["fish"]},
				}[shell]
				cmd := exec.Command(binary, append(append(args, path), strings.Split(test.line, " ")...)...)
				cmd.Env = append(os.Environ(), "HOME="+dir, "XDG_CONFIG_HOME="+dir, "XDG_DATA_HOME="+dir)
				out, err := cmd.CombinedOutput()
				got := strings.Fields(string(out))
				if err != nil || !slices.Contains(got, test.want) || slices.Contains(got, test.not) {
					t.Errorf("%q: error %v, offered %q, want %s and not %s", test.line, err, got, test.want, test.not)
				}
			}
		})
	}
}

func TestRunOptionsTakeACommand(t *testing.T) {
	options, err := parseRunOptions([]string{"-c", "a.kdl", "--", "foot", "--session", "-c"})
	if err != nil || options.session || options.configPath != "a.kdl" || !slices.Equal(options.command, []string{"foot", "--session", "-c"}) {
		t.Errorf("options = %+v, error %v", options, err)
	}
	if _, err := parseRunOptions([]string{"foot"}); err == nil {
		t.Error("a command without -- was taken")
	}
}
