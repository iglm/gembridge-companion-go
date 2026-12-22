# Chase parity super-update (v0.14.2, Chase v0.37.0 tanda 2, GemBridge v0.12.5)

The companion now matches Chase as a complement: it **plans and
verifies**; execution lives in Chase. Everything is deterministic and
read-only: no shell, no network, no secrets, no writes. Chase stays
complete without GemBridge; this is an optional external hand.

New tool: `workflow_chase_parity` (51 tools total).

| Action | What it does | Chase origin |
|---|---|---|
| `capabilities` | Parity map and hard boundary (what never crosses) | all |
| `swarm_plan` | Decomposes into subagents with roles, detects dependencies (serial) and holds consequential tasks for the owner | M-296/M-299 |
| `filita_plan` | Person-like FIFO queue, batches of 12, "finishing this mission" acknowledgement and fast-local shortcut | M-300 |
| `local_model` | Local model recommended by RAM, tested in Spanish, own engine, no Ollama | M-280/M-281 |
| `auxiliaries` | 11-class auxiliary map, local first | M-291/M-292 |
| `chainlog_verify` | Verifies a hash-chained JSONL ledger and Merkle root; detects edits, deletions and reordering | M-301 |
| `panel_llm` | How to decide per job over the monthly panel, no frozen prices | M-294/M-295 |
| `reasoning_format` | Visible "🧠 Thoughts" block with secrets redacted | M-290 |

## Guardrails

- Max 12 subtasks per batch; the real ceiling is the daily budget
  checked in advance, not a fixed subagent quota.
- Consequential work (delete, send, pay, publish, sign) never runs
  inside the swarm: it returns for owner confirmation, one by one.
- The producer never approves itself: opposition and quality control
  are roles distinct from execution.
- Only digests travel: never personal or field content on a public
  chain; OpenTimestamps anchoring is opt-in and free.
- House truth: Chase does use AI, extremely efficiently, with local
  hands at 0 tokens and a model only where language adds value.

## Example

```json
{"action": "swarm_plan", "ram_gb": 16,
 "tasks": ["check the cost", "find the risk", "propose the way out"]}
```

Returns the deployment announcement, workers sized to the machine,
batches with a role per subtask and anything held for the owner.

## v0.13.0 — Chase v0.22.3 / GemBridge v0.12.3 parity

New actions: `local_tools_60` (M-304, 60 tools in 12 families), `smart_queue` (M-311), `offline_plan` (M-315), `biz_trading` (M-316, paper trading only), `bacteriano` (M-258), `never_return` (M-317/M-318/M-319: gold, document and image without handing work back) and `freedom` (M-320: frequent/open/deep profiles with a hard daily cap). Still read-only planning and verification; execution stays in Chase.

## v0.14.0 — Chase v0.37.0 tanda 2 parity

Chase 0.37.0 (commit `5364cf09923323513607212e1b3331ac2e6c2a8a`) wired tanda 2 into
the binary and desktop: `desktopbackend`/`nucleo` cores, a
deterministic zero-token router and token-guarded local desktop
routes, Linux-only at this stage. The companion mirrors it
read-only with `workflow_chase_parity action=tanda2`: isolated
profile (personal/finca/trabajo), line diff (500-line cap per
text), fertilizer mini-app (kg/ha × ha), WCAG contrast (AA
normal text ≥ 4.5) and light mode by RAM (≤4 GB: 8000 context,
concurrency 1, no animations/thumbnails/preload), plus the local
desktop routes map (notes, preview, memory, project, profile).
`capabilities` declares `chase_version` 0.37.0 and the exact
`chase_commit`. Honest, like Chase: real hardware/engine,
Android keystore and signing stay blocked or cancelled; the
companion never fakes them and executes nothing.

## v0.14.1 — declared GemBridge v0.12.4 parity (2026-12-18)

Upstream GemBridge reached v0.12.4 (`workspace_context` deduplication across ephemeral Web-AI sessions and ambient-context auto-load off by default, `TASK_GATEWAY_AUTO_LOAD_CONTEXT=off`). The companion does not govern that context: it only updates the declared parity (`gembridge_version` 0.12.4 in `capabilities` and in the MCP description, with test) and the Go toolchain 1.22 → 1.24. No behaviour or tool changes: still 51 tools.
## v0.14.2 — declared GemBridge v0.12.5 parity (2026-12-22)

Upstream GemBridge reached v0.12.5 with the GHSA-4x66-75p8-cfrc security fix, Pure MCP Hub Router mode, 1-RTT batching and network/SQLite fixes. The companion only updates declared parity (`gembridge_version` 0.12.5, companion 0.14.2) and its test; no behaviour or tool changes.
