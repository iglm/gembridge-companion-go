<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>한국어</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Lucas Mateo Tabares Franco의 프로필</a></p>

# gembridge-companion-go

**Lucas Mateo Tabares Franco**의 GemBridge용 **Go** companion. Python companion(`iglm/gembridge-companion` v0.5.1)과 **완전히 동등한** 독립 공개 프로젝트: **51개 MCP `workflow_*` 도구**, 증거 게이트가 있는 미션 큐, zero-wait 위임, 쿼터, 컨텍스트, 체크포인트, ops를 단일 바이너리와 표준 라이브러리만으로. GemBridge 원본 브랜치(**mingzi206-gh**의 작품, MIT 라이선스)와 Python companion과 나란히 업데이트됩니다.

**단단한 경계:** 이 저장소의 코드는 스스로 운영 환경에 연결하지 않으며 자격 증명이나 비공개 데이터를 담지 않습니다; 배포는 되돌릴 수 있는 백업과 함께하는 운영자의 결정입니다. 명령을 실행하거나 콘솔, 데스크톱, 휴대전화를 제어하지도 않습니다(`allow_shell: false`): 기록과 파일을 검증하며, 실제 실행은 생산자의 기계나 기기에서 일어납니다. 모든 코드와 예제는 합성입니다.

## 한눈에 보는 아키텍처

```mermaid
flowchart LR
    A[AI 클라이언트] --> B[GemBridge MCP]
    B --> C[Go companion - 실험적]
    C --> D[미션 큐<br/>리스 + 하트비트]
    C --> E[코드화된 차단 B-*]
    C --> F[SHA-256 증거]
    C --> G[생산자와 다른<br/>검증자]
    C --> H[fail-closed 쿼터]
```

## 오늘 포함된 것(v0.12.0, GemBridge v0.12.2 호환)

v0.12.0(2026-12-16): Chase와의 슈퍼 동등성 업데이트 — `workflow_chase_parity`는 읽기 전용으로 계획하고 검증합니다: 역할이 있는 swarm과 서브에이전트, 사람 같은 작은 큐, Ollama 없이 RAM에 따른 로컬 모델, 보조 모델 지도, chainlog/Merkle 검증, 월간 LLM 패널, 비밀이 가려진 보이는 생각. 상세: [docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md).

v0.10.0(2026-12-15): 안전한 읽기 전용 외부 손 `workflow_external_hands` — 워크스페이스 파일 검사, 네트워크 진단, 제한된 웹 읽기, anti-SSRF, shell/cookies/자격 증명 없이, OAuth/페어링을 건드리지 않음. 상세: [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md). v0.9.1(2026-12-13): 48개 도구가 네 가지 MCP 주석(`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`)을 실제 동작에 따라 명시적 불리언으로 선언합니다. M8ven 같은 MCP 디렉터리의 요건입니다; 다음 배포 준비 완료, 운영 환경은 검증된 재배포까지 v0.9.0에 머뭅니다. v0.9.0(2026-12-13, [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md) 참조): 저장할 때마다 `queue.json.bak-*` 백업 자동 회전 —최근 20개 + 14일간 하루 1개 + 8주간 주 1개; 초과분은 원본을 치우기 전에 검증된 SHA-256 매니페스트와 함께 압축 보관; 살아 있는 큐와 복구 사본은 불가침; 환경으로 설정 가능— 에 더해 소음 없는 주간 점검을 위한 CLI `retention backups`(기본 dry-run)와 `retention budget`(디렉터리별 바이트 예산, 초과 시 종료 코드 2). 운영 환경 측정: 백업 428개, 가지치기 없이 쌓인 346.916.047 바이트.

v0.8.0(2026-12-13, [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md) 참조): CLI로 안전한 보존과 청소(`retention plan|archive|artifacts`, 기본 dry-run) —완료된 미션은 90일 후 또는 200개를 넘으면 컴팩트한 인덱스와 SHA-256로 검증된 보관본과 함께 살아 있는 큐 밖으로 보관; 차단/진행 중은 결코 건드리지 않음— 과 해시/크기/나이별 APK/MSIX/ZIP/EXE 산출물 목록. 거기서는 정확한 중복이나 검증된 보관 사본만 매니페스트와 함께 지웁니다; 대체된 버전은 보고만 하며 유일한 사본은 불가침입니다.

v0.7.0(2026-12-13, [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md) 참조): 검증 가능한 증거 게이트 —제출과 완료를 위한 SHA-256으로 묶인 보고서와 실행된 테스트 기록(`test_evidence`, 로그 재해시); legacy 미션은 선언만으로 더는 통과하지 않음; 검증자는 생산자, 리스 보유자, 제출자와 다름; 발견별 면제—, 컨텍스트 위생(선언된 생략이 있는 제한/컴팩트 목록, 상한 있는 이력과 로그, 중복 없는 시작), 서버가 검증하는 것과 증거 있는 최종 기기 증명을 가르는 Xbox/Windows/Android 패키지 preflight(`workflow_package_preflight`와 CLI `package-check`). 운영 환경은 검증된 재배포까지 v0.6.0에 머뭅니다.

v0.6.0(2026-12-13, [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md) 참조): mingzi206-gh(MIT)의 GemBridge v0.12.0과의 검증된 호환성과 Python 대신 운영 환경에서 도는 companion 프로세스. 같은 큐로, 클라이언트 재페어링 없이.

## 이전(v0.5.0, 한 번의 호출로 큐 요약)

v0.5.0(2026-12-13, [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md) 참조): `workflow_queue_brief`는 Gemini 같은 클라이언트를 위해 한 번의 호출로 큐를 요약합니다 —정확한 개수, 단단한 바이트 예산 아래 선언된 생략이 있는 컴팩트 항목, 만료된 리스, 준비된 Markdown, 차례마다 정확히 하나의 인간 결정— 선택적 통합 경로 건강과 CLI `queue-brief` 포함. 읽기 전용: 결코 청하거나 자격 증명을 보내지 않습니다.

## 이전(v0.4.0, 완전 동등성 + 배선된 생태계 + 회복력)

v0.4.0(2026-12-13 승인 계획, [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md) 참조): 5가지 생태계 정책이 이미 실제 큐 위에서 돕니다(`workflow_ops_observe`와 CLI `ecosystem-eval`, `--apply` 없이는 읽기 전용). 5분 유예와 이벤트 있는 시도로 만료된 리스 자동 복구(세 번째 튕김에서 차단 `B-SIN-ACTIVIDAD`), 재시작 사이에도 지속되는 소음 방지. 집의 유일한 companion: Python판은 사전 백업과 함께 2026-12-13에 지워졌습니다.

v0.3.1(2026-12-13 깊은 분석, [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md) 참조): `operation_id`로 멱등한 청구(응답을 잃은 뒤 재시도해도 두 번째 미션을 청구하지 않음), fsync + `.bak` 백업과 손상 복구가 있는 영속 저장, 소유자와 고아 복구가 있는 잠금, 건강한 경로와 5xx 서비스를 가르는 `route-check`.

| 패키지 | 해결하는 것 |
|---|---|
| `internal/server` | stdio 경유 MCP JSON-RPC 2.0 서버: 51개 `workflow_*` 도구, read/write/mixed 모드, 증거 게이트, 위임 |
| `internal/missionqueue` | 상태 기계가 있는 배치 큐, JSON schema v2 영속성, 리비전, 휴대용 잠금, 묶인 재개 |
| `internal/companion` | 리스, 하트비트, `B-*` 차단, 생산자와 다른 검증자가 있는 S/M/L 큐 |
| `internal/contexttools` | 컨텍스트 선택기, CSV 프로필, diff/rollback 체크포인트, 세션 재개 + CLI |
| `internal/delegatetools` | Zero-wait 위임: prepare, 컴팩트 status, 바이트 상한 있는 report |
| `internal/batchtools` | Claims validate, evidence pack, 살아 있는 이름 있는 prompt render |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard, CSV 스키마, claims 감사, 링크, DOI, 소수 |
| `internal/quotatools` / `internal/p1tools` | 단계별 프로필, invoice, delta read, 복구 인덱스, 쿼터 달력 |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run, fail-closed readiness, 해시로 이어진 납품 영수증 |
| `internal/templates` / `internal/blockerinbox` | 13개 범용 템플릿과 차단 받은편지함 |
| `internal/notas` | 묶인 Markdown 노트: 유일 ID, `[[id]]`, 유형별 템플릿, 태그, 깨진/고아 링크, 백링크, 생성 인덱스(zk 아이디어, 자체 MIT 코드) |
| `internal/features` / `internal/evidence` / `internal/quota` | 첨부, 기준, 의존, SHA-256 영수증, fail-closed 쿼터 |
| `internal/ecosystem` | 생태계 개선 v0.3.0: 정직한 점화, 검증 재배정, S/M/L 봉쇄 하나의 결정, 새 소식 없을 때 소음 방지 침묵, 가벼운 시작 기억([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | 한 번의 호출로 큐 요약: 정확한 개수, 선언된 생략, 바이트 예산, 유일한 결정 |
| `internal/packagecheck` | Xbox/Windows/Android 패키지 preflight: 정체성, 늘어나는 버전, 해시별 산출물과 자산; 기기 증명은 증거와 함께 분리 |
| `internal/routehealth` | 재시도, 지터 있는 백오프, 실패 분류가 있는 공개 경로 점검; 빈 응답은 멈춘 서비스가 아님([2026-12-13 사건](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | 단일 바이너리: MCP 서버(기본), 합성 `version`, `demo`, `ecosystem`, `context` CLI, 재시도와 백오프 있는 공개 경로 `route-check` |

Go 표준 라이브러리만: 외부 의존성 0.

## 사용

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

데모는 합성 미션을 만들고, 생산자가 청하고, 해시 있는 증거를 붙이며, 다른 검증자가 닫습니다. 기대 출력(JSON): 미션 `M-demo`, 상태 `terminada`, 다른 생산자와 검증자, 증거의 SHA-256 영수증.

## 검증

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[GitHub Actions에서 CI 녹색]
```

테스트가 다루는 것: 완전한 생애 주기, 자기를 검증할 수 없는 생산자, 점유된 리스와 하트비트, 코드 없는 차단 거부, S → M → L 순서, 증거 영수증, fail-closed 쿼터.

## Python companion과의 동등성

완전 동등성은 v0.2.0에서 달성됐고 각 패키지에서 테스트로 검증됩니다. 살아 있는 행렬은 [docs/paridad-companion.md](docs/paridad-companion.md)에 있고 Python companion 문서는 `docs/companion-python/`에 삽니다. GemBridge나 Python companion의 새 버전마다 검토되고 나란히 옮겨집니다.

## 영어 요약

Lucas Mateo Tabares Franco의 GemBridge용 Go companion. Python companion과 완전히 동등: stdio JSON-RPC 2.0 경유 50개 MCP workflow 도구, 검증 가능한 증거 게이트가 있는 미션 큐(해시로 묶인 보고서와 실행된 테스트 기록, 다른 검증자), 서버 메타데이터 점검과 기기 증명을 가르는 Xbox/Windows/Android 패키지 preflight, zero-wait 위임, 쿼터 회계, 컨텍스트 도구, ops 패턴. 표준 라이브러리만, 단일 바이너리. GemBridge 자체는 mingzi206-gh의 작품(MIT); 이 companion은 원본 브랜치를 따르며 명시적 명령 없이는 운영 환경을 결코 건드리지 않습니다.

## 라이선스

MIT. 저자: Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh(MIT).
