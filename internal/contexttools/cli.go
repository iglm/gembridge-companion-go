package contexttools

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Main is the port of `python -m gembridge_companion.context_tools
// {select|checkpoint|diff|rollback|resume} ...`. It returns a process
// exit code: 0 on success, 2 on usage errors (argparse), 1 on runtime
// errors. Flags may be interspersed with positionals, as with argparse.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: gembridge-companion-context {select|checkpoint|diff|rollback|resume} ...")
		return 2
	}
	cmd, rest := args[0], args[1:]
	positionals, flags, err := parseArgs(rest)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, err)
		return 1
	}
	printJSON := func(v any) int {
		encoded, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return fail(err)
		}
		fmt.Fprintln(stdout, string(encoded))
		return 0
	}
	switch cmd {
	case "select":
		if len(positionals) != 1 {
			fmt.Fprintln(stderr, "usage: select root [--query Q] [--budget N] [--pin PATH]...")
			return 2
		}
		budget := 8000
		if raw, ok := flags["budget"]; ok && len(raw) > 0 {
			n, err := strconv.Atoi(raw[len(raw)-1])
			if err != nil {
				fmt.Fprintln(stderr, "invalid --budget value:", raw[len(raw)-1])
				return 2
			}
			budget = n
		}
		query := ""
		if raw, ok := flags["query"]; ok && len(raw) > 0 {
			query = raw[len(raw)-1]
		}
		fmt.Fprint(stdout, RenderSelectionMarkdown(
			SelectContext(positionals[0], query, budget, flags["pin"])))
		return 0
	case "checkpoint":
		if len(positionals) < 2 {
			fmt.Fprintln(stderr, "usage: checkpoint root path... [--label L]")
			return 2
		}
		label := ""
		if raw, ok := flags["label"]; ok && len(raw) > 0 {
			label = raw[len(raw)-1]
		}
		manifest, err := CreateCheckpoint(positionals[0], positionals[1:], label)
		if err != nil {
			return fail(err)
		}
		return printJSON(manifest)
	case "diff":
		if len(positionals) != 2 {
			fmt.Fprintln(stderr, "usage: diff root checkpoint")
			return 2
		}
		diff, err := DiffCheckpoint(positionals[0], positionals[1])
		if err != nil {
			return fail(err)
		}
		fmt.Fprint(stdout, diff)
		return 0
	case "rollback":
		if len(positionals) < 2 {
			fmt.Fprintln(stderr, "usage: rollback root checkpoint [path...]")
			return 2
		}
		var paths []string
		if len(positionals) > 2 {
			paths = positionals[2:]
		}
		result, err := Rollback(positionals[0], positionals[1], paths)
		if err != nil {
			return fail(err)
		}
		return printJSON(result)
	case "resume":
		queue, memory := "", ""
		if raw, ok := flags["queue"]; ok && len(raw) > 0 {
			queue = raw[len(raw)-1]
		}
		if raw, ok := flags["memory"]; ok && len(raw) > 0 {
			memory = raw[len(raw)-1]
		}
		fmt.Fprintln(stdout, OpeningBriefText(BuildResumeCards(queue, memory, 5)))
		return 0
	default:
		fmt.Fprintln(stderr, "unknown command:", cmd)
		return 2
	}
}

// parseArgs splits --flag value / --flag=value pairs from positionals.
func parseArgs(args []string) ([]string, map[string][]string, error) {
	var positionals []string
	flags := map[string][]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--") && len(arg) > 2 {
			name, value, hasValue := strings.Cut(arg[2:], "=")
			if !hasValue {
				if i+1 >= len(args) {
					return nil, nil, fmt.Errorf("flag --%s needs a value", name)
				}
				i++
				value = args[i]
			}
			flags[name] = append(flags[name], value)
			continue
		}
		positionals = append(positionals, arg)
	}
	return positionals, flags, nil
}
