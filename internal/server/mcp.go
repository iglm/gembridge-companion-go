// Package server is the Go port of the Python companion's server.py:
// a newline-delimited JSON-RPC 2.0 MCP server over stdio exposing the
// 51 workflow_* tools, access modes and mixed-access validation.
package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/iglm/gembridge-companion-go/internal/p1tools"
)

const Version = "0.14.1"

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Access      string         `json:"access"`
}

var Tools []Tool
var PhaseProfiles map[string][]string
var toolByName map[string]Tool

func init() {
	if err := json.Unmarshal([]byte(toolsJSON), &Tools); err != nil {
		panic(err)
	}
	if err := json.Unmarshal([]byte(phaseProfilesJSON), &PhaseProfiles); err != nil {
		panic(err)
	}
	Tools = append(Tools, Tool{
		Name:        "workflow_external_hands",
		Description: "Bounded read-only external hands: capabilities, safe workspace file inspection (hash, symlink-contained), public network diagnosis and bounded public web reading. Anti-SSRF on URL, DNS and redirects; no shell, cookies, credentials or writes.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{
			"action": map[string]any{"type": "string", "enum": []string{"capabilities", "inspect_file", "network_diagnose", "web_read"}},
			"path":   map[string]any{"type": "string", "description": "Workspace-relative path or read-root alias for inspect_file"},
			"url":    map[string]any{"type": "string", "description": "Public http/https URL for network_diagnose or web_read"},
		}, "required": []string{"action"}, "additionalProperties": false},
		Access: "read",
	})
	Tools = append(Tools, Tool{
		Name:        "workflow_chase_encargos",
		Description: "Live wire Chase<->Gemini: list/claim/heartbeat/deliver big assignments Chase left in the shared workspace encargos/ dir. Claim takes an atomic 30-min lease (live lease never stolen), only the holder heartbeats/delivers, delivery needs an evidence section; Chase verifies mechanically afterwards. Actions: list, status (read); claim, heartbeat, deliver (write).",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{
			"action":       map[string]any{"type": "string", "enum": []string{"list", "status", "claim", "heartbeat", "deliver"}},
			"id":           map[string]any{"type": "string", "description": "ENC-... assignment id"},
			"worker":       map[string]any{"type": "string", "description": "Worker name, e.g. gemini"},
			"result":       map[string]any{"type": "string", "description": "Delivery markdown with evidence section (deliver)"},
			"only_pending": map[string]any{"type": "boolean"},
			"limit":        map[string]any{"type": "integer"},
		}, "required": []string{"action"}, "additionalProperties": false},
		Access: "mixed",
	})
	Tools = append(Tools, Tool{
		Name:        "workflow_chase_parity",
		Description: "Chase parity super-update (read-only planning/verification, no shell/network/secrets/writes): capabilities map, swarm_plan (parallel subagents with roles, dependency detection, consequential tasks held for owner), filita_plan (person-like FIFO queue in batches of 12), local_model (tested-by-RAM advice, own engine, no Ollama), auxiliaries (11-class map, local first), chainlog_verify (hash-chain JSONL + Merkle root), panel_llm (monthly panel decision guide), reasoning_format (visible thoughts, secrets redacted), local_tools_60 (M-304 catalog, 12 families), smart_queue (M-311), offline_plan (M-315), biz_trading (M-316 paper), bacteriano (M-258), never_return (M-317/318/319), freedom (M-320 budget profiles) and tanda2 (Chase v0.37.0 tanda 2 wired in: isolated profiles, line diff, fertilizer mini-app, WCAG contrast, light mode by RAM, local desktop routes map). Parity with Chase v0.37.0 (commit 5364cf09) and GemBridge v0.12.4. Execution stays in Chase; the companion plans and verifies. Chase is complete without GemBridge: this is an optional external hand.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{
			"action":   map[string]any{"type": "string", "enum": []string{"capabilities", "swarm_plan", "filita_plan", "local_model", "auxiliaries", "chainlog_verify", "panel_llm", "reasoning_format", "local_tools_60", "smart_queue", "offline_plan", "biz_trading", "bacteriano", "never_return", "freedom", "tanda2"}},
			"tasks":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Subtasks/requests for swarm_plan or filita_plan, in arrival order"},
			"current":  map[string]any{"type": "string", "description": "Mission currently running, for filita_plan acknowledgement"},
			"ram_gb":   map[string]any{"type": "number", "description": "Device RAM in GB for local_model / swarm worker sizing"},
			"lines":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Hash-chained JSONL entries for chainlog_verify"},
			"thoughts": map[string]any{"type": "string", "description": "Visible reasoning text for reasoning_format (secrets are redacted)"},
			"profile": map[string]any{"type": "string", "description": "tanda2 profile: personal, finca or trabajo (isolated data)"},
			"antes": map[string]any{"type": "string", "description": "tanda2 diff: text before"},
			"despues": map[string]any{"type": "string", "description": "tanda2 diff: text after"},
			"color_a": map[string]any{"type": "string", "description": "tanda2 WCAG contrast color A (#RRGGBB)"},
			"color_b": map[string]any{"type": "string", "description": "tanda2 WCAG contrast color B (#RRGGBB)"},
			"kg_por_ha": map[string]any{"type": "number", "description": "tanda2 fertilizer dose in kg per hectare"},
			"hectareas": map[string]any{"type": "number", "description": "tanda2 fertilizer area in hectares"},
		}, "required": []string{"action"}, "additionalProperties": false},
		Access: "read",
	})
	toolByName = map[string]Tool{}
	for _, t := range Tools {
		toolByName[t.Name] = t
	}
}

var mixedTools = map[string]bool{
	"workflow_mission_next": true, "workflow_quota_invoice": true,
	"workflow_session_disposable": true, "workflow_retrieval_index": true,
	"workflow_delivery_receipt": true, "workflow_ops_observe": true,
	"workflow_chase_encargos": true,
}

// ValidateMixedAccess mirrors _validate_mixed_access (fail-closed).
func ValidateMixedAccess(name string, args map[string]any) (string, error) {
	switch name {
	case "workflow_mission_next":
		claim, ok := args["claim"].(bool)
		if _, present := args["claim"]; present && !ok {
			return "", fmt.Errorf("claim must be a boolean")
		}
		if claim {
			return "write", nil
		}
		return "read", nil
	case "workflow_quota_invoice":
		rec, present := args["record"]
		if present && rec != nil {
			l, ok := rec.([]any)
			if !ok {
				return "", fmt.Errorf("record must be a list")
			}
			if len(l) > 0 {
				return "write", nil
			}
		}
		return "read", nil
	case "workflow_session_disposable":
		action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "start")))
		if action != "start" && action != "check" && action != "close" {
			return "", fmt.Errorf("action must be start, check or close")
		}
		if action == "check" {
			return "read", nil
		}
		return "write", nil
	case "workflow_retrieval_index":
		action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "query")))
		if action != "build" && action != "query" {
			return "", fmt.Errorf("action must be build or query")
		}
		if action == "build" {
			return "write", nil
		}
		return "read", nil
	case "workflow_delivery_receipt":
		action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "build")))
		if action != "build" && action != "verify" && action != "list" {
			return "", fmt.Errorf("action must be build, verify or list")
		}
		persist, ok := args["persist"].(bool)
		if _, present := args["persist"]; present && !ok {
			return "", fmt.Errorf("persist must be a boolean")
		}
		if persist && action != "build" {
			return "", fmt.Errorf("persist only applies to action=build")
		}
		if persist {
			return "write", nil
		}
		return "read", nil
	case "workflow_chase_encargos":
		action := strings.ToLower(strings.TrimSpace(strOr(args["action"], "list")))
		switch action {
		case "list", "status":
			return "read", nil
		case "claim", "heartbeat", "deliver":
			return "write", nil
		}
		return "", fmt.Errorf("action must be list, status, claim, heartbeat or deliver")
	case "workflow_ops_observe":
		persist, ok := args["persist"].(bool)
		if _, present := args["persist"]; present && !ok {
			return "", fmt.Errorf("persist must be a boolean")
		}
		if persist {
			return "write", nil
		}
		return "read", nil
	}
	return "", fmt.Errorf("no mixed-access validator for %s", name)
}

func schemaLedger() []map[string]any {
	rows := []map[string]any{}
	for _, t := range Tools {
		b, _ := json.Marshal(map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema})
		chars := len([]rune(string(b)))
		rows = append(rows, map[string]any{"name": t.Name, "access": t.Access,
			"schema_chars": chars, "schema_tokens_est": (chars + 3) / 4})
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i]["schema_chars"].(int) > rows[j]["schema_chars"].(int)
	})
	return rows
}

type Handler func(args map[string]any) (map[string]any, error)

type MCPServer struct {
	Companion *Companion
	handlers  map[string]Handler
}

func NewMCPServer(c *Companion) *MCPServer {
	s := &MCPServer{Companion: c}
	s.handlers = c.Handlers()
	return s
}

func rpcError(id any, code int, msg string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": code, "message": msg}}
}

// Handle processes one JSON-RPC message; nil means notification.
func (s *MCPServer) Handle(message any) map[string]any {
	msg, ok := message.(map[string]any)
	if !ok {
		return rpcError(nil, -32600, "invalid request: not an object")
	}
	method, _ := msg["method"].(string)
	id, hasID := msg["id"]
	if !hasID || id == nil {
		return nil
	}
	params, _ := msg["params"].(map[string]any)
	if msg["params"] != nil && params == nil {
		return rpcError(id, -32602, "invalid params: not an object")
	}
	if params == nil {
		params = map[string]any{}
	}
	var result any
	var err error
	switch method {
	case "initialize":
		pv := strOr(params["protocolVersion"], "2024-11-05")
		result = map[string]any{
			"protocolVersion": pv,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "gembridge-companion-go", "version": Version},
		}
	case "ping":
		result = map[string]any{}
	case "tools/list":
		result, err = s.toolsList(params)
	case "tools/call":
		result = s.callTool(params)
	default:
		return rpcError(id, -32601, "method not found: "+method)
	}
	if err != nil {
		return rpcError(id, -32603, err.Error())
	}
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

// toolAnnotations declares the four MCP tool hints explicitly for every
// tool (M8ven/OpenAI directory requirement). Classification follows the
// handler's real behaviour: read-access tools never write; mixed tools can
// write depending on arguments, so they are not read-only. Destructive
// marks tools that can overwrite or terminally change existing state.
// Idempotent marks tools whose repeated call adds no further effect.
// Open-world marks the only tool that may reach the network (the optional
// route-health probe inside queue brief); everything else is local.
func toolAnnotations(t Tool) map[string]any {
	destructive := map[string]bool{
		"workflow_mission_transition":  true, // overwrites mission state
		"workflow_mission_complete":    true, // terminal state change
		"workflow_checkpoint_rollback": true, // restores files over current ones
		"workflow_session_disposable":  true, // close ends the session
		"workflow_retrieval_index":     true, // build replaces the index
	}
	idempotentWrite := map[string]bool{
		"workflow_mission_next":       true, // operation_id claim key
		"workflow_mission_heartbeat":  true, // refreshes the same lease
		"workflow_verify_incremental": true, // cache converges to same state
	}
	openWorld := map[string]bool{
		"workflow_queue_brief":    true, // optional route-health HTTP probe
		"workflow_external_hands": true, // bounded public network/web reads
	}
	return map[string]any{
		"readOnlyHint":    t.Access == "read",
		"destructiveHint": destructive[t.Name],
		"idempotentHint":  t.Access == "read" || idempotentWrite[t.Name],
		"openWorldHint":   openWorld[t.Name],
		"accessMode":      t.Access,
	}
}

func (s *MCPServer) toolsList(params map[string]any) (map[string]any, error) {
	phase := strings.ToLower(strOr(params["phase"], strOr(params["profile"], "")))
	selected := Tools
	if phase != "" {
		names, ok := PhaseProfiles[phase]
		if !ok {
			return nil, fmt.Errorf("unknown phase %q", phase)
		}
		set := map[string]bool{}
		for _, n := range names {
			set[n] = true
		}
		selected = nil
		for _, t := range Tools {
			if set[t.Name] {
				selected = append(selected, t)
			}
		}
	}
	detail := strings.ToLower(strOr(params["detail"], "full"))
	if detail != "full" && detail != "terse" {
		return nil, fmt.Errorf("detail must be full or terse")
	}
	out := []map[string]any{}
	for _, t := range selected {
		desc := t.Description
		if detail == "terse" {
			desc = p1tools.TerseDescription(desc, 90)
		}
		out = append(out, map[string]any{
			"name": t.Name, "description": desc, "inputSchema": t.InputSchema,
			"annotations": toolAnnotations(t),
		})
	}
	return map[string]any{"tools": out}, nil
}

func toolError(text string) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": true}
}

func (s *MCPServer) callTool(params map[string]any) map[string]any {
	name := strOr(params["name"], "")
	args, _ := params["arguments"].(map[string]any)
	if params["arguments"] != nil && args == nil {
		return toolError("error: arguments must be an object")
	}
	if args == nil {
		args = map[string]any{}
	}
	def, known := toolByName[name]
	if known {
		props, _ := def.InputSchema["properties"].(map[string]any)
		var unknown []string
		for k, v := range args {
			if _, ok := props[k]; !ok {
				unknown = append(unknown, k)
			}
			if l, ok := v.([]any); ok && len(l) > 200 {
				return toolError(fmt.Sprintf("error: argument %q exceeds 200 items", k))
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			allowed := make([]string, 0, len(props))
			for k := range props {
				allowed = append(allowed, k)
			}
			sort.Strings(allowed)
			return toolError(fmt.Sprintf("error: unknown arguments %v; allowed: %v", unknown, allowed))
		}
		if def.Access == "mixed" {
			if _, err := ValidateMixedAccess(name, args); err != nil {
				return toolError("error: " + err.Error())
			}
		}
	}
	handler, ok := s.handlers[name]
	if !ok || !known {
		return toolError("unknown tool: " + name)
	}
	payload, err := handler(args)
	if err != nil {
		return toolError("error: " + err.Error())
	}
	if mid := strOr(args["mission_id"], ""); mid != "" && name != "workflow_quota_invoice" {
		_ = s.Companion.recordQuota(mid, "tool", name,
			estimateTokensAny(args)+estimateTokensAny(payload), false)
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(b)}},
		"structuredContent": payload, "isError": false,
	}
}

// Serve runs newline-delimited JSON-RPC over stdio.
func (s *MCPServer) Serve(in io.Reader, out io.Writer) int {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var message any
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			enc.Encode(rpcError(nil, -32700, "parse error"))
			continue
		}
		if resp := s.Handle(message); resp != nil {
			enc.Encode(resp)
		}
	}
	if err := sc.Err(); err != nil {
		enc.Encode(rpcError(nil, -32700, "parse error: input line too long or unreadable"))
		return 1
	}
	return 0
}
