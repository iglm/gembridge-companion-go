# Chase parity super-update (v0.12.0)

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
