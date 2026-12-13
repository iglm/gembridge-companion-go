// Command gembridge-companion-go is the Go companion for GemBridge:
// a standalone stdio MCP server (46 workflow_* tools) ported from the
// Python companion, plus the original synthetic demo. It never touches
// the production GemBridge service unless an operator points it at a
// state directory of their own choosing.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/companion"
	"github.com/iglm/gembridge-companion-go/internal/contexttools"
	"github.com/iglm/gembridge-companion-go/internal/evidence"
	"github.com/iglm/gembridge-companion-go/internal/server"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "version", "--version", "-version":
			fmt.Println("gembridge-companion-go", server.Version)
			return
		case "demo":
			if err := demo(); err != nil {
				fmt.Fprintln(os.Stderr, "demo:", err)
				os.Exit(1)
			}
			return
		case "context":
			os.Exit(contexttools.Main(args[1:], os.Stdout, os.Stderr))
		}
	}
	// Default: MCP stdio server, same flags/env as the Python companion.
	fs := flag.NewFlagSet("gembridge-companion-go", flag.ExitOnError)
	home, _ := os.UserHomeDir()
	defaultState := os.Getenv("GEMBRIDGE_COMPANION_HOME")
	if defaultState == "" {
		defaultState = filepath.Join(home, ".gembridge-companion")
	}
	defaultWorkspace := os.Getenv("GEMBRIDGE_COMPANION_WORKSPACE")
	if defaultWorkspace == "" {
		defaultWorkspace, _ = os.Getwd()
	}
	stateDir := fs.String("state-dir", defaultState,
		"Directory for persisted queue state (default: $GEMBRIDGE_COMPANION_HOME or ~/.gembridge-companion)")
	workspace := fs.String("workspace", defaultWorkspace,
		"Workspace root confining context/checkpoint/CSV tools (default: $GEMBRIDGE_COMPANION_WORKSPACE or cwd)")
	fs.Parse(args)
	companionSvc := server.NewCompanion(*stateDir, *workspace)
	os.Exit(server.NewMCPServer(companionSvc).Serve(os.Stdin, os.Stdout))
}

// demo runs one synthetic mission through the full lifecycle with
// invented data only: create, claim, evidence, distinct verifier.
func demo() error {
	q := companion.NewQueue()
	if _, err := q.Create("M-demo", "synthetic demo mission", companion.SizeS); err != nil {
		return err
	}
	if _, err := q.Claim("M-demo", "agent-producer", time.Minute); err != nil {
		return err
	}
	receipt := evidence.ForBytes("demo-evidence.txt", []byte("synthetic evidence"))
	if _, err := q.SubmitForVerification("M-demo", []string{"sha256:" + receipt.SHA256}); err != nil {
		return err
	}
	m, err := q.Verify("M-demo", "agent-verifier", true)
	if err != nil {
		return err
	}
	out := map[string]any{
		"mission":  m.ID,
		"status":   m.Status,
		"producer": m.Producer,
		"verifier": m.Verifier,
		"evidence": receipt,
		"tools":    len(server.Tools),
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
