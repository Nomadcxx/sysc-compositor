package cli

import (
	"fmt"
	"strings"

	"github.com/Nomadcxx/sysc-compositor/internal/ipc"
)

var (
	subcommands = []string{"msg", "validate", "touch-probe", "completions"}
	msgRequests = []string{
		"version", "outputs", "workspaces", "windows", "layers", "keyboard-layouts", "focused-output",
		"focused-window", "pick-window", "pick-color", "action", "output", "event-stream", "request-error",
		"overview-state", "casts",
	}
	outputActions    = []string{"off", "on", "mode", "custom-mode", "modeline", "scale", "transform", "position", "vrr", "hdr"}
	completionShells = []string{"bash", "fish", "zsh"}
)

// actionCommand spells an IPC action as its command, FocusColumn as focus-column.
func actionCommand(action string) string {
	var command strings.Builder
	for i, r := range action {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				command.WriteByte('-')
			}
			r += 'a' - 'A'
		}
		command.WriteRune(r)
	}
	return command.String()
}

// completions prints a shell's completion script.
func completions(name string, args []string, env Env) int {
	if len(args) != 1 {
		return usage(name, env, "completions needs a shell: "+strings.Join(completionShells, ", "))
	}
	script, ok := map[string]string{"bash": bashCompletion, "fish": fishCompletion, "zsh": zshCompletion}[args[0]]
	if !ok {
		return usage(name, env, fmt.Sprintf("no completions for %s, only for %s", args[0], strings.Join(completionShells, ", ")))
	}
	actions := make([]string, len(ipc.Actions))
	for i, action := range ipc.Actions {
		actions[i] = actionCommand(action)
	}
	fmt.Fprint(env.Stdout, strings.NewReplacer(
		"@SUBCOMMANDS@", strings.Join(subcommands, " "),
		"@REQUESTS@", strings.Join(msgRequests, " "),
		"@ACTIONS@", strings.Join(actions, " "),
		"@OUTPUT_ACTIONS@", strings.Join(outputActions, " "),
		"@SHELLS@", strings.Join(completionShells, " "),
	).Replace(script))
	return 0
}

const bashCompletion = `# bash completion for sysc-compositor
_sysc_compositor() {
    local cur=${COMP_WORDS[COMP_CWORD]} prev=${COMP_WORDS[COMP_CWORD-1]} words=
    COMPREPLY=()
    case $prev in
        -c|--config) compopt -o filenames; mapfile -t COMPREPLY < <(compgen -f -- "$cur"); return ;;
    esac
    local at=2
    case ${COMP_WORDS[1]} in
        msg)
            case ${COMP_WORDS[2]} in -j|--json) at=3 ;; esac
            if ((COMP_CWORD == at)); then
                words="@REQUESTS@"
                ((at == 2)) && words+=" --json"
            elif [[ ${COMP_WORDS[at]} == action ]] && ((COMP_CWORD == at + 1)); then
                words="@ACTIONS@"
            elif [[ ${COMP_WORDS[at]} == output ]] && ((COMP_CWORD == at + 2)); then
                words="@OUTPUT_ACTIONS@"
            fi ;;
        completions) ((COMP_CWORD == 2)) && words="@SHELLS@" ;;
        validate) words="--config" ;;
        touch-probe) words="--display --timeout --no-window --until-stroke" ;;
        *)
            words="--session --config"
            ((COMP_CWORD == 1)) && words+=" --version @SUBCOMMANDS@" ;;
    esac
    mapfile -t COMPREPLY < <(compgen -W "$words" -- "$cur")
}
complete -F _sysc_compositor sysc-compositor
`

const fishCompletion = `# fish completion for sysc-compositor
function __sysc_compositor_at
    # The words before the one being completed, without the program and --json.
    set -l words (commandline -opc)[2..]
    set words (string match -v -r -- '^(-j|--json)$' $words)
    test "$words" = "$argv"
end
function __sysc_compositor_output_action
    set -l words (commandline -opc)[2..]
    set words (string match -v -r -- '^(-j|--json)$' $words)
    test (count $words) -eq 3; and test "$words[1..2]" = "msg output"
end
complete -c sysc-compositor -f
complete -c sysc-compositor -n __fish_use_subcommand -a "@SUBCOMMANDS@"
complete -c sysc-compositor -n __fish_use_subcommand -l session -d "Run as the login session"
complete -c sysc-compositor -n __fish_use_subcommand -s V -l version -d "Print the version"
complete -c sysc-compositor -n "__fish_use_subcommand; or __fish_seen_subcommand_from validate" -s c -l config -r -F -d "Config file"
complete -c sysc-compositor -n "__sysc_compositor_at msg" -a "@REQUESTS@"
complete -c sysc-compositor -n "__sysc_compositor_at msg" -s j -l json -d "Print JSON"
complete -c sysc-compositor -n "__sysc_compositor_at msg action" -a "@ACTIONS@"
complete -c sysc-compositor -n __sysc_compositor_output_action -a "@OUTPUT_ACTIONS@"
complete -c sysc-compositor -n "__sysc_compositor_at completions" -a "@SHELLS@"
complete -c sysc-compositor -n "__fish_seen_subcommand_from touch-probe" -l display -r
complete -c sysc-compositor -n "__fish_seen_subcommand_from touch-probe" -l timeout -r
complete -c sysc-compositor -n "__fish_seen_subcommand_from touch-probe" -l no-window
complete -c sysc-compositor -n "__fish_seen_subcommand_from touch-probe" -l until-stroke
`

const zshCompletion = `#compdef sysc-compositor
_sysc-compositor() {
    local at=3
    case $words[CURRENT-1] in
        -c|--config) _files; return ;;
    esac
    if ((CURRENT == 2)); then
        compadd -- @SUBCOMMANDS@ --session --config --version
        return
    fi
    case $words[2] in
        msg)
            [[ $words[3] == (-j|--json) ]] && at=4
            if ((CURRENT == at)); then
                compadd -- @REQUESTS@
                if ((at == 3)); then compadd -- --json; fi
            elif [[ $words[at] == action ]] && ((CURRENT == at + 1)); then
                compadd -- @ACTIONS@
            elif [[ $words[at] == output ]] && ((CURRENT == at + 2)); then
                compadd -- @OUTPUT_ACTIONS@
            fi ;;
        completions) if ((CURRENT == 3)); then compadd -- @SHELLS@; fi ;;
        validate) compadd -- --config ;;
        touch-probe) compadd -- --display --timeout --no-window --until-stroke ;;
        *) compadd -- --session --config ;;
    esac
}
if [[ $funcstack[1] == _sysc-compositor ]]; then
    _sysc-compositor "$@"
else
    compdef _sysc-compositor sysc-compositor
fi
`
