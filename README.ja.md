<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>日本語</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Lucas Mateo Tabares Franco のプロフィール</a></p>

# gembridge-companion-go

**Lucas Mateo Tabares Franco** による、GemBridge のための **Go** companion。Python companion（`iglm/gembridge-companion` v0.5.1）と**完全に対等**な、独立した公開プロジェクト：**51のMCP `workflow_*` ツール**、証拠ゲート付きミッションキュー、zero-wait 委任、クォータ、コンテキスト、チェックポイント、ops を、単一バイナリと標準ライブラリのみで。GemBridge のオリジナルブランチ（**mingzi206-gh** の作品、MITライセンス）と Python companion と並行して更新されます。

**硬い境界：**このリポジトリのコードは自ら本番に接続せず、認証情報やプライベートデータを含みません。デプロイは可逆なバックアップを伴う運用者の決定です。コマンドを実行したり、コンソール、デスクトップ、携帯を制御したりもしません（`allow_shell: false`）：記録とファイルを検証し、実際の実行は生産者のマシンやデバイスで起こります。すべてのコードと例は合成です。

## アーキテクチャの概要

```mermaid
flowchart LR
    A[AIクライアント] --> B[GemBridge MCP]
    B --> C[Go companion - 実験的]
    C --> D[ミッションキュー<br/>リース + ハートビート]
    C --> E[コード化されたブロック B-*]
    C --> F[SHA-256証拠]
    C --> G[生産者とは別の<br/>検証者]
    C --> H[fail-closedクォータ]
```

## 今日含まれるもの（v0.12.0、GemBridge v0.12.2互換）

v0.12.0（2026-12-16）：Chaseとのスーパー対等アップデート — `workflow_chase_parity` は読み取り専用で計画し検証します：役割付き swarm とサブエージェント、人らしい小さいキュー、OllamaなしでRAMによるローカルモデル、補助モデルマップ、chainlog/Merkle検証、月次LLMパネル、秘密を伏せた可視思考。詳細：[docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md)。

v0.10.0（2026-12-15）：安全な読み取り専用の外部の手 `workflow_external_hands` — ワークスペースファイル検査、ネットワーク診断、制限付きウェブ読み取り、anti-SSRF、shell/cookies/認証情報なし、OAuth/ペアリングに触れません。詳細：[docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md)。v0.9.1（2026-12-13）：48ツールは4つのMCPアノテーション（`readOnlyHint`、`destructiveHint`、`idempotentHint`、`openWorldHint`）を実際の振る舞いに応じた明示的ブール値として宣言します。M8venのようなMCPディレクトリの要件です。次回デプロイの準備ができており、本番は検証済み再デプロイまで v0.9.0 のままです。v0.9.0（2026-12-13、[docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md) 参照）：保存のたびに `queue.json.bak-*` バックアップを自動ローテーション —最近20件 + 14日間1日1件 + 8週間1週1件。超過分は、オリジナルを退ける前に検証されたSHA-256マニフェスト付きで圧縮アーカイブされます。生きたキューと復旧コピーは不可侵。環境で設定可能— に加え、騒音のない週次チェックのためのCLI `retention backups`（既定dry-run）と `retention budget`（ディレクトリごとのバイト予算、超過で終了コード2）。本番で測定：バックアップ428件、剪定なしで蓄積346.916.047バイト。

v0.8.0（2026-12-13、[docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md) 参照）：CLIによる安全な保持とクリーンアップ（`retention plan|archive|artifacts`、既定dry-run）—完了したミッションは90日後、または200件を超えたときに、コンパクトなインデックスとSHA-256で検証されたアーカイブ付きで生きたキューからアーカイブされます。ブロック中/進行中は決して触れません— と、ハッシュ/サイズ/年齢によるAPK/MSIX/ZIP/EXE成果物の目録。そこでは完全な重複または検証済みアーカイブコピーのみがマニフェスト付きで削除されます。置き換えられたバージョンは報告のみで、唯一のコピーは不可侵です。

v0.7.0（2026-12-13、[docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md) 参照）：検証可能な証拠ゲート —提出と完了のための、SHA-256で結ばれたレポートと実行済みテスト記録（`test_evidence`、ログ再ハッシュ）。legacyミッションは宣言だけではもう通りません。検証者は生産者、リース保持者、提出者とは別です。所見ごとの免除—、コンテキスト衛生（宣言された省略付きの制限/コンパクトリスト、上限付き履歴とログ、重複なし起動）、そしてサーバーが検証するものと証拠付き最終デバイス証明を分けるXbox/Windows/Androidパッケージpreflight（`workflow_package_preflight` とCLI `package-check`）。本番は検証済み再デプロイまで v0.6.0 のままです。

v0.6.0（2026-12-13、[docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md) 参照）：mingzi206-gh（MIT）のGemBridge v0.12.0との検証済み互換性と、Pythonの代わりに本番で動くcompanionプロセス。同じキューで、クライアントの再ペアリングなし。

## 以前（v0.5.0、1回の呼び出しでキュー要約）

v0.5.0（2026-12-13、[docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md) 参照）：`workflow_queue_brief` はGeminiのようなクライアントのために1回の呼び出しでキューを要約します —正確な件数、硬いバイト予算の下で宣言された省略付きコンパクト項目、期限切れリース、準備できたMarkdown、ターンごとにちょうど1つの人間の決定— オプションの統合ルート健全性とCLI `queue-brief` 付き。読み取り専用：決して請求せず認証情報を送りません。

## 以前（v0.4.0、完全対等 + 配線された生態系 + 回復力）

v0.4.0（2026-12-13承認計画、[docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md) 参照）：5つの生態系ポリシーはすでに実際のキューの上で動いています（`workflow_ops_observe` とCLI `ecosystem-eval`、`--apply` なしでは読み取り専用）。5分の猶予とイベント付き試行による期限切れリースの自動回復（3回目の跳ね返りでブロック `B-SIN-ACTIVIDAD`）、再起動間でも持続する騒音防止。家の唯一のcompanion：Python版は事前バックアップ付きで2026-12-13に削除されました。

v0.3.1（2026-12-13深層分析、[docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md) 参照）：`operation_id` による冪等な請求（応答喪失後の再試行で2つ目のミッションを請求しません）、fsync + `.bak` バックアップと破損回復付きの永続保存、所有者と孤児回復付きロック、健全なルートと5xxサービスを区別する `route-check`。

| パッケージ | 解決すること |
|---|---|
| `internal/server` | stdio経由MCP JSON-RPC 2.0サーバー：51の `workflow_*` ツール、read/write/mixedモード、証拠ゲート、委任 |
| `internal/missionqueue` | 状態機械付きバッチキュー、JSON schema v2永続化、リビジョン、可搬ロック、結ばれた再開 |
| `internal/companion` | リース、ハートビート、`B-*` ブロック、生産者とは別の検証者付きS/M/Lキュー |
| `internal/contexttools` | コンテキストセレクタ、CSVプロファイル、diff/rollbackチェックポイント、セッション再開 + CLI |
| `internal/delegatetools` | Zero-wait委任：prepare、コンパクトstatus、バイト上限付きreport |
| `internal/batchtools` | Claims validate、evidence pack、生きた名前付きprompt render |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard、CSVスキーマ、claims監査、リンク、DOI、小数 |
| `internal/quotatools` / `internal/p1tools` | フェーズ別プロファイル、invoice、delta read、回復インデックス、クォータカレンダー |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run、fail-closed readiness、ハッシュ連鎖納品領収書 |
| `internal/templates` / `internal/blockerinbox` | 13の汎用テンプレートとブロック受信箱 |
| `internal/notas` | 結ばれたMarkdownノート：一意ID、`[[id]]`、タイプ別テンプレート、タグ、壊れた/孤児リンク、バックリンク、生成インデックス（zkのアイデア、自前MITコード） |
| `internal/features` / `internal/evidence` / `internal/quota` | 添付、基準、依存、SHA-256領収書、fail-closedクォータ |
| `internal/ecosystem` | 生態系改善 v0.3.0：正直な点火、検証の再割り当て、S/M/L封じ込め1決定、新規なしの騒音防止沈黙、軽い起動メモリ（[docs](docs/mejoras-ecosistema.md)） |
| `internal/queuebrief` | 1回の呼び出しでキュー要約：正確な件数、宣言された省略、バイト予算、唯一の決定 |
| `internal/packagecheck` | Xbox/Windows/Androidパッケージpreflight：同一性、増加するバージョン、ハッシュによる成果物とアセット。デバイス証明は証拠付きで分離 |
| `internal/routehealth` | 再試行、ジッタ付きバックオフ、故障分類付き公開ルートチェック。空応答は固まったサービスではありません（[2026-12-13インシデント](docs/incidente-ruta-externa-2026-12-13.md)） |
| `cmd/gembridge-companion-go` | 単一バイナリ：MCPサーバー（既定）、合成の `version`、`demo`、`ecosystem`、`context` CLI、再試行とバックオフ付き公開ルート `route-check` |

Go標準ライブラリのみ：外部依存ゼロ。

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

デモは合成ミッションを作成し、生産者が請求し、ハッシュ付き証拠を添付し、別の検証者が閉じます。期待出力（JSON）：ミッション `M-demo`、状態 `terminada`、異なる生産者と検証者、証拠のSHA-256領収書。

## 検証

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[GitHub ActionsでCI緑]
```

テストがカバーするもの：完全なライフサイクル、自分を検証できない生産者、占有リースとハートビート、コードなしブロックの却下、S → M → L順序、証拠領収書、fail-closedクォータ。

## Python companionとの対等

完全対等は v0.2.0 で達成され、各パッケージでテストにより検証されます。生きたマトリクスは [docs/paridad-companion.md](docs/paridad-companion.md) にあり、Python companionの文書は `docs/companion-python/` にあります。GemBridgeやPython companionの各新バージョンはレビューされ並行して移植されます。

## 英語要約

Lucas Mateo Tabares FrancoによるGemBridgeのためのGo companion。Python companionと完全に対等：stdio JSON-RPC 2.0経由の50のMCP workflowツール、検証可能な証拠ゲート付きミッションキュー（ハッシュで結ばれたレポートと実行済みテスト記録、別の検証者）、サーバーメタデータチェックとデバイス証明を分けるXbox/Windows/Androidパッケージpreflight、zero-wait委任、クォータ会計、コンテキストツール、opsパターン。標準ライブラリのみ、単一バイナリ。GemBridge自体はmingzi206-ghの作品（MIT）。このcompanionはオリジナルブランチを追い、明示的命令なしに本番に決して触れません。

## ライセンス

MIT。著者：Lucas Mateo Tabares Franco。GemBridge © mingzi206-gh（MIT）。
