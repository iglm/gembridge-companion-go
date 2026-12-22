<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.24-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.24">
  <img src="https://img.shields.io/badge/estado-v0.14.2--gembridge--v0.12.5-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>English</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Profile of Lucas Mateo Tabares Franco</a></p>

# gembridge-companion-go

Companion in **Go** for GemBridge, by **Lucas Mateo Tabares Franco**. Independent, public project at **full parity** with the Python companion (`iglm/gembridge-companion` v0.5.1): **51 MCP `workflow_*` tools**, mission queue with an evidence gate, zero-wait delegation, quotas, context, checkpoints and ops, in a single binary and standard library only. It is updated in step with the original GemBridge branch (work of **mingzi206-gh**, MIT license) and with the Python companion.

**Hard boundary:** this repository's code does not connect itself to production and contains no credentials or private data; deploying it is the operator's decision with a reversible backup. It also does not execute commands or control console, desktop or phone (`allow_shell: false`): it validates records and files, and real execution happens on the producer's machine or device. All code and examples are synthetic.

## Architecture at a glance

```mermaid
flowchart LR
    A[AI client] --> B[GemBridge MCP]
    B --> C[Go companion - experimental]
    C --> D[Mission queue<br/>lease + heartbeat]
    C --> E[Coded blocks B-*]
    C --> F[SHA-256 evidence]
    C --> G[Verifier distinct<br/>from the producer]
    C --> H[Fail-closed quotas]
```

## What's included today (v0.14.2, compatible with GemBridge v0.12.5 and Chase v0.37.0 tanda 2)

v0.14.2 (2026-12-22): declared parity with GemBridge v0.12.5. Upstream, v0.12.5 fixes GHSA-4x66-75p8-cfrc with exact positive allowlists per subcommand, adds Pure MCP Hub Router mode (`--hub-only`), 1-RTT batching and network/SQLite fixes. The companion does not govern those routes: it updates `gembridge_version` to 0.12.5 and its own version to 0.14.2, with no tool changes.

v0.14.1 (2026-12-18): declared parity with GemBridge v0.12.4
(upstream `mingzi206-gh/GemBridge`, MIT): `capabilities` and the MCP
description declare `gembridge_version` 0.12.4. Upstream, v0.12.4
turns ambient-context auto-load off by default
(`TASK_GATEWAY_AUTO_LOAD_CONTEXT=off`); that is governed by the
GemBridge configuration, not by the companion, whose behaviour does
not change. Go toolchain 1.22 → 1.24 (no external dependencies:
standard library only) and the tool count corrected to 51 in the
Windows instructions and release notes.

v0.14.0 (2026-12-17): parity with Chase v0.37.0 tanda 2 wired in
(commit `5364cf09923323513607212e1b3331ac2e6c2a8a`) — new read-only
`workflow_chase_parity action=tanda2`: isolated
personal/finca/trabajo profiles, line diff, fertilizer
mini-app, WCAG contrast, light mode by RAM and the
token-guarded local desktop routes map; `capabilities` declares
Chase's exact version and commit. Detail:
[docs/paridad-chase.md](docs/paridad-chase.md) /
[EN](docs/paridad-chase.en.md).

v0.12.0 (2026-12-16): super parity update with Chase — `workflow_chase_parity` plans and verifies read-only: swarm and subagents with roles, person-like little queue, local model by RAM without Ollama, auxiliary map, chainlog/Merkle verification, monthly LLM panel and visible thoughts with secrets redacted. Detail: [docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md).

v0.10.0 (2026-12-15): safe read-only external hand `workflow_external_hands` — workspace file inspection, network diagnostics and bounded web reading, anti-SSRF, with no shell/cookies/credentials and without touching OAuth/pairings. Detail: [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md). v0.9.1 (2026-12-13): the 48 tools declare the four MCP annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) as explicit booleans according to their real behavior, a requirement of MCP directories such as M8ven; ready for the next deployment, production stays on v0.9.0 until a verified redeploy. v0.9.0 (2026-12-13, see [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md)): automatic rotation of `queue.json.bak-*` backups after every save —20 recent + 1 daily for 14 days + 1 weekly for 8 weeks; the excess is archived compressed with a SHA-256 manifest verified before removing originals; live queue and recovery copy untouchable; configurable by environment— plus CLI `retention backups` (dry-run by default) and `retention budget` (byte budget per directory, exit 2 if exceeded) for a noiseless weekly check. Measured in production: 428 backups, 346,916,047 accumulated bytes without pruning.

v0.8.0 (2026-12-13, see [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md)): safe retention and cleanup by CLI (`retention plan|archive|artifacts`, dry-run by default) —completed missions are archived out of the live queue after 90 days or upon exceeding 200, with a compact index and archive verified by SHA-256; blocked/in-progress never touched— and an inventory of APK/MSIX/ZIP/EXE artifacts by hash/size/age where only exact duplicates or verified archived copies are deleted, with a manifest; superseded versions are only reported and the sole copy is untouchable.

v0.7.0 (2026-12-13, see [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md)): verifiable-evidence gate —report bound by SHA-256 and executed-test record (`test_evidence`, log re-hashed) to submit and to complete; a legacy mission no longer passes as declared; verifier distinct from producer, lease holder and submitter; exemptions per finding—, context hygiene (bounded/compact list with declared omission, capped history and log, duplicate-free startup) and package preflight for Xbox/Windows/Android (`workflow_package_preflight` and CLI `package-check`) that separates what the server validates from the on-device proof with evidence. Production stays on v0.6.0 until a verified redeploy.

v0.6.0 (2026-12-13, see [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md)): verified compatibility with GemBridge v0.12.0 by mingzi206-gh (MIT) and companion process in production in place of the Python one, with the same queue and without re-pairing clients.

## Before (v0.5.0, queue summary in one call)

v0.5.0 (2026-12-13, see [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md)): `workflow_queue_brief` summarizes the queue in a single call for clients such as Gemini —exact counts, compact entries with declared omission under a hard byte budget, expired leases, ready Markdown and exactly one human decision per turn— with optional integrated route health and CLI `queue-brief`. Read-only: it never claims or sends credentials.

## Before (v0.4.0, full parity + wired ecosystem + resilience)

v0.4.0 (plan approved 2026-12-13, see [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md)): the 5 ecosystem policies already run over the real queue (`workflow_ops_observe` and CLI `ecosystem-eval`, read-only without `--apply`), automatic recovery of expired leases with a 5 min grace and attempts with events (at the third bounce, block `B-SIN-ACTIVIDAD`), and persistent anti-noise between restarts. Sole house companion: the Python one was deleted on 2026-12-13 with a prior backup.

v0.3.1 (deep analysis 2026-12-13, see [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md)): idempotent claim with `operation_id` (retrying after a lost response does not claim a second mission), durable save with fsync + `.bak` backup and corruption recovery, lock with owner and orphan recovery, and `route-check` that distinguishes a healthy route from a service in 5xx.

| Package | What it solves |
|---|---|
| `internal/server` | MCP JSON-RPC 2.0 server over stdio: 51 `workflow_*` tools, read/write/mixed modes, evidence gate, delegation |
| `internal/missionqueue` | Batch queue with state machine, JSON schema v2 persistence, revision, portable lock, linked reopening |
| `internal/companion` | S/M/L queue with lease, heartbeat, `B-*` blocks and verifier distinct from the producer |
| `internal/contexttools` | Context selector, CSV profile, diff/rollback checkpoints, session resume + CLI |
| `internal/delegatetools` | Zero-wait delegation: prepare, compact status, report with byte cap |
| `internal/batchtools` | Claims validate, evidence pack, prompt render with live names |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard, CSV schema, claims audit, links, DOI, decimals |
| `internal/quotatools` / `internal/p1tools` | Profiles by phase, invoice, delta read, recovery index, quota calendar |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run, fail-closed readiness, hash-chained delivery receipts |
| `internal/templates` / `internal/blockerinbox` | 13 generic templates and block inbox |
| `internal/notas` | Linked Markdown notes: unique ID, `[[id]]`, templates by type, tags, broken/orphan links, backlinks and generated index (zk ideas, own MIT code) |
| `internal/features` / `internal/evidence` / `internal/quota` | Attachments, criteria, dependencies, SHA-256 receipts, fail-closed quota |
| `internal/ecosystem` | Ecosystem improvements v0.3.0: honest ignition, verification reassignment, S/M/L containment one decision, anti-noise silence with no news, lightweight startup memory ([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | Queue summary in one call: exact counts, declared omission, byte budget, single decision |
| `internal/packagecheck` | Package preflight for Xbox/Windows/Android: identity, increasing version, artifact and assets by hash; on-device proof separate with evidence |
| `internal/routehealth` | Public route check with retries, backoff with jitter and failure classification; an empty response is not a hung service ([incident 2026-12-13](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | Single binary: MCP server (default), synthetic `version`, `demo` and `ecosystem`, `context` CLI, public-route `route-check` with retries and backoff |

Go standard library only: zero external dependencies.

## Use

```bash
go test ./...
go run ./cmd/gembridge-companion-go version
go run ./cmd/gembridge-companion-go demo
go run ./cmd/gembridge-companion-go ecosystem  # 5 políticas de ecosistema, datos sintéticos
go run ./cmd/gembridge-companion-go queue-brief --markdown  # parte de cola en una hoja
go run ./cmd/gembridge-companion-go route-check  # ruta pública GemBridge: reintentos con backoff, sin credenciales ni reclamos
go run ./cmd/gembridge-companion-go package-check metadata.json  # preflight Xbox/Windows/Android: metadatos en servidor, prueba en dispositivo aparte
# Servidor MCP stdio (mismos flags/env que el companion Python):
go run ./cmd/gembridge-companion-go --state-dir ~/.gembridge-companion --workspace .
```

The demo creates a synthetic mission, a producer claims it, attaches hashed evidence and a distinct verifier closes it. Expected output (JSON): mission `M-demo`, state `terminada`, different producer and verifier, and a SHA-256 receipt of the evidence.

## Verification

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[CI green on GitHub Actions]
```

The tests cover: full life cycle, producer that cannot verify itself, busy lease and heartbeat, block without code rejected, S → M → L order, evidence receipts and fail-closed quota.

## Parity with the Python companion

Full parity reached in v0.2.0 and verified by tests in every package. The living matrix is in [docs/paridad-companion.md](docs/paridad-companion.md) and the Python companion's documentation lives in `docs/companion-python/`. Each new version of GemBridge or of the Python companion is reviewed and ported in step.

## English summary

Go companion for GemBridge by Lucas Mateo Tabares Franco, at full parity with the Python companion: 50 MCP workflow tools over stdio JSON-RPC 2.0, mission queue with a verifiable-evidence gate (hash-bound report plus executed-test record, distinct verifier), package preflight for Xbox/Windows/Android separating server metadata checks from on-device proof, zero-wait delegation, quota accounting, context tools and ops patterns. Standard library only, single binary. GemBridge itself is by mingzi206-gh (MIT); this companion tracks the original branch and never touches production without explicit orders.

## License

MIT. Author: Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh (MIT).
