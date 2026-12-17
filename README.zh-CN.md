<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>中文简体</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Lucas Mateo Tabares Franco 的个人主页</a></p>

# gembridge-companion-go

**Lucas Mateo Tabares Franco** 为 GemBridge 写的 **Go** companion。独立、公开的项目，与 Python companion（`iglm/gembridge-companion` v0.5.1）**完全对等**：**51 个 MCP `workflow_*` 工具**、带证据关卡的任务队列、zero-wait 委派、配额、上下文、检查点和运维，单一二进制，仅标准库。它与 GemBridge 原始分支（**mingzi206-gh** 的作品，MIT 许可证）和 Python companion 同步更新。

**硬边界：**本仓库的代码不会自行连接生产环境，也不包含凭据或私有数据；部署它是由操作者以可逆备份做出的决定。它也不执行命令，不控制控制台、桌面或手机（`allow_shell: false`）：它验证记录和文件，真正的执行发生在生产者的机器或设备上。所有代码和示例都是合成的。

## 架构一览

```mermaid
flowchart LR
    A[AI 客户端] --> B[GemBridge MCP]
    B --> C[Go companion - 实验性]
    C --> D[任务队列<br/>租约 + 心跳]
    C --> E[编码阻塞 B-*]
    C --> F[SHA-256 证据]
    C --> G[与生产者不同的<br/>验证者]
    C --> H[fail-closed 配额]
```

## 今日包含内容（v0.12.0，兼容 GemBridge v0.12.2）

v0.12.0（2026-12-16）：与 Chase 的超级对等更新 — `workflow_chase_parity` 只读地计划和验证：带角色的 swarm 和子智能体、像人一样的小队列、无 Ollama 按 RAM 的本地模型、辅助模型地图、chainlog/Merkle 验证、每月 LLM 面板和带秘密脱敏的可见思考。详情：[docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md)。

v0.10.0（2026-12-15）：安全的只读外部之手 `workflow_external_hands` — 工作区文件检查、网络诊断和有界的网页读取，防 SSRF，无 shell/cookies/凭据，不触碰 OAuth/配对。详情：[docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md)。v0.9.1（2026-12-13）：48 个工具按其真实行为将四个 MCP 注解（`readOnlyHint`、`destructiveHint`、`idempotentHint`、`openWorldHint`）声明为显式布尔值，这是 M8ven 等 MCP 目录的要求；已准备好下一次部署，生产环境在验证过的重新部署之前仍停留在 v0.9.0。v0.9.0（2026-12-13，见 [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md)）：每次保存后自动轮换 `queue.json.bak-*` 备份 —20 个最近的 + 14 天内每天 1 个 + 8 周内每周 1 个；多余的以 SHA-256 清单压缩归档，在移除原件之前验证；活队列和恢复副本不可触碰；可通过环境配置— 外加 CLI `retention backups`（默认 dry-run）和 `retention budget`（每目录字节预算，超限退出码 2），用于无噪声的每周检查。在生产环境测得：428 个备份，未清理积累 346.916.047 字节。

v0.8.0（2026-12-13，见 [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md)）：通过 CLI 的安全保留与清理（`retention plan|archive|artifacts`，默认 dry-run）—已完成的任务在 90 天后或超过 200 个时归档出活队列，带紧凑索引和经 SHA-256 验证的归档；阻塞/进行中的从不触碰— 以及按哈希/大小/年龄的 APK/MSIX/ZIP/EXE 制品清单，其中只删除完全重复的或已验证的归档副本，带清单；被取代的版本只报告，唯一副本不可触碰。

v0.7.0（2026-12-13，见 [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md)）：可验证证据关卡 —由 SHA-256 绑定的报告和已执行测试记录（`test_evidence`，日志重新哈希）用于提交和完成；legacy 任务不再以声明通过；验证者与生产者、租约持有者和提交者不同；按发现豁免—、上下文卫生（有界/紧凑列表带声明的省略、带上限的历史和日志、无重复启动）和 Xbox/Windows/Android 包预检（`workflow_package_preflight` 和 CLI `package-check`），把服务器验证的内容与带证据的设备端证明分开。生产环境在验证过的重新部署之前仍停留在 v0.6.0。

v0.6.0（2026-12-13，见 [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md)）：与 mingzi206-gh（MIT）的 GemBridge v0.12.0 经验证的兼容性，以及 companion 进程在生产环境中替代 Python 版本，同一队列，无需重新配对客户端。

## 此前（v0.5.0，一次调用的队列摘要）

v0.5.0（2026-12-13，见 [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md)）：`workflow_queue_brief` 在一次调用中为 Gemini 等客户端摘要队列 —精确计数、硬字节预算下带声明省略的紧凑条目、过期租约、现成的 Markdown 和每回合恰好一个人类决定— 带可选的集成路线健康和 CLI `queue-brief`。只读：从不认领也不发送凭据。

## 此前（v0.4.0，完全对等 + 生态接线 + 韧性）

v0.4.0（计划于 2026-12-13 批准，见 [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md)）：5 项生态政策已在真实队列上运行（`workflow_ops_observe` 和 CLI `ecosystem-eval`，无 `--apply` 时只读），过期租约的自动恢复带 5 分钟宽限和带事件的尝试（第三次反弹时阻塞 `B-SIN-ACTIVIDAD`），以及重启之间持久的防噪声。本家唯一的 companion：Python 版本已于 2026-12-13 在事先备份后删除。

v0.3.1（2026-12-13 深度分析，见 [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md)）：带 `operation_id` 的幂等认领（响应丢失后重试不会认领第二个任务），带 fsync + `.bak` 备份和损坏恢复的持久保存，带所有者和孤儿恢复的锁，以及区分健康路线与 5xx 服务的 `route-check`。

| 包 | 解决什么 |
|---|---|
| `internal/server` | 通过 stdio 的 MCP JSON-RPC 2.0 服务器：51 个 `workflow_*` 工具，read/write/mixed 模式，证据关卡，委派 |
| `internal/missionqueue` | 带状态机的批次队列，JSON schema v2 持久化，修订，可移植锁，关联重开 |
| `internal/companion` | 带租约、心跳、`B-*` 阻塞和与生产者不同的验证者的 S/M/L 队列 |
| `internal/contexttools` | 上下文选择器，CSV 画像，diff/rollback 检查点，会话恢复 + CLI |
| `internal/delegatetools` | Zero-wait 委派：prepare、紧凑 status、带字节上限的 report |
| `internal/batchtools` | Claims validate、evidence pack、带活名称的 prompt render |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard、CSV 模式、claims 审计、链接、DOI、小数 |
| `internal/quotatools` / `internal/p1tools` | 按阶段画像、invoice、delta read、恢复索引、配额日历 |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run、fail-closed 就绪、哈希链交付收据 |
| `internal/templates` / `internal/blockerinbox` | 13 个通用模板和阻塞收件箱 |
| `internal/notas` | 关联的 Markdown 笔记：唯一 ID、`[[id]]`、按类型模板、标签、断链/孤儿、反向链接和生成的索引（zk 的想法，自有 MIT 代码） |
| `internal/features` / `internal/evidence` / `internal/quota` | 附件、标准、依赖、SHA-256 收据、fail-closed 配额 |
| `internal/ecosystem` | 生态改进 v0.3.0：诚实点火、验证重新指派、S/M/L 遏制一个决定、无新消息时防噪声沉默、轻量启动记忆（[docs](docs/mejoras-ecosistema.md)） |
| `internal/queuebrief` | 一次调用的队列摘要：精确计数、声明的省略、字节预算、单一决定 |
| `internal/packagecheck` | Xbox/Windows/Android 包预检：身份、递增版本、按哈希的制品和资产；设备端证明带证据分开 |
| `internal/routehealth` | 带重试、带抖动退避和故障分类的公开路线检查；空响应不是挂死的服务（[2026-12-13 事件](docs/incidente-ruta-externa-2026-12-13.md)） |
| `cmd/gembridge-companion-go` | 单一二进制：MCP 服务器（默认）、合成的 `version`、`demo` 和 `ecosystem`、`context` CLI、带重试和退避的公开路线 `route-check` |

仅 Go 标准库：零外部依赖。

## 使用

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

演示创建一个合成任务，生产者认领它，附上带哈希的证据，由不同的验证者关闭。预期输出（JSON）：任务 `M-demo`，状态 `terminada`，生产者和验证者不同，以及证据的 SHA-256 收据。

## 验证

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[GitHub Actions 上 CI 变绿]
```

测试覆盖：完整生命周期、生产者不能验证自己、忙碌租约和心跳、无代码阻塞被拒绝、S → M → L 顺序、证据收据和 fail-closed 配额。

## 与 Python companion 的对等

完全对等在 v0.2.0 达成，并在每个包中由测试验证。活矩阵在 [docs/paridad-companion.md](docs/paridad-companion.md)，Python companion 的文档在 `docs/companion-python/`。GemBridge 或 Python companion 的每个新版本都会被审查并同步移植。

## 英文摘要

Lucas Mateo Tabares Franco 为 GemBridge 写的 Go companion，与 Python companion 完全对等：通过 stdio JSON-RPC 2.0 的 50 个 MCP workflow 工具、带可验证证据关卡的任务队列（哈希绑定的报告加已执行测试记录、不同的验证者）、把服务器元数据检查与设备端证明分开的 Xbox/Windows/Android 包预检、zero-wait 委派、配额核算、上下文工具和运维模式。仅标准库，单一二进制。GemBridge 本身是 mingzi206-gh 的作品（MIT）；这个 companion 跟踪原始分支，未经明确命令从不触碰生产环境。

## 许可证

MIT。作者：Lucas Mateo Tabares Franco。GemBridge © mingzi206-gh（MIT）。
