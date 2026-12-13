// Command gembridge-companion-go is the experimental Go companion for
// GemBridge. It is a test project: it never touches the production
// GemBridge service, its pairings or its mission queue.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/iglm/gembridge-companion-go/internal/companion"
	"github.com/iglm/gembridge-companion-go/internal/evidence"
)

const version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println("gembridge-companion-go", version)
	case "demo":
		if err := demo(); err != nil {
			fmt.Fprintln(os.Stderr, "demo:", err)
			os.Exit(1)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: gembridge-companion-go <version|demo>")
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
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
