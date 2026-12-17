<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>Русский</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Профиль Lucas Mateo Tabares Franco</a></p>

# gembridge-companion-go

Companion на **Go** для GemBridge, от **Lucas Mateo Tabares Franco**. Независимый публичный проект с **полным паритетом** относительно Python-companion (`iglm/gembridge-companion` v0.5.1): **51 инструмент MCP `workflow_*`**, очередь миссий с воротами доказательств, делегирование zero-wait, квоты, контекст, контрольные точки и ops, в одном бинарнике и только стандартная библиотека. Обновляется параллельно с оригинальной веткой GemBridge (работа **mingzi206-gh**, лицензия MIT) и с Python-companion.

**Жёсткая граница:** код этого репозитория не подключается сам к продакшену и не содержит учётных данных или частных данных; развёртывание — решение оператора с обратимой резервной копией. Он также не выполняет команды и не управляет консолью, рабочим столом или телефоном (`allow_shell: false`): проверяет записи и файлы, а настоящее выполнение происходит на машине или устройстве производителя. Весь код и примеры синтетические.

## Архитектура с одного взгляда

```mermaid
flowchart LR
    A[ИИ-клиент] --> B[GemBridge MCP]
    B --> C[Go-companion - экспериментальный]
    C --> D[Очередь миссий<br/>аренда + heartbeat]
    C --> E[Кодированные блокировки B-*]
    C --> F[Доказательства SHA-256]
    C --> G[Проверяющий, отличный<br/>от производителя]
    C --> H[Квоты fail-closed]
```

## Что включено сегодня (v0.12.0, совместим с GemBridge v0.12.2)

v0.12.0 (2026-12-16): супер-обновление паритета с Chase — `workflow_chase_parity` планирует и проверяет только на чтение: swarm и субагенты с ролями, человекообразная маленькая очередь, локальная модель по RAM без Ollama, карта вспомогательных моделей, проверка chainlog/Merkle, ежемесячная LLM-панель и видимые мысли с отредактированными секретами. Деталь: [docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md).

v0.10.0 (2026-12-15): безопасная внешняя рука только на чтение `workflow_external_hands` — инспекция файлов workspace, диагностика сети и ограниченное чтение веба, anti-SSRF, без shell/cookies/учётных данных и без касания OAuth/сопряжений. Деталь: [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md). v0.9.1 (2026-12-13): 48 инструментов объявляют четыре аннотации MCP (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) как явные булевы значения согласно их настоящему поведению, требование MCP-каталогов вроде M8ven; готово к следующему развёртыванию, продакшен остаётся на v0.9.0 до проверенного передеплоя. v0.9.0 (2026-12-13, см. [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md)): автоматическая ротация резервных копий `queue.json.bak-*` после каждого сохранения —20 недавних + 1 ежедневная за 14 дней + 1 еженедельная за 8 недель; избыток архивируется сжатым с манифестом SHA-256, проверенным перед удалением оригиналов; живая очередь и копия восстановления неприкосновенны; настраивается через окружение— плюс CLI `retention backups` (dry-run по умолчанию) и `retention budget` (бюджет байтов на каталог, выход 2 при превышении) для бесшумной еженедельной проверки. Измерено в продакшене: 428 резервных копий, 346.916.047 накопленных байтов без прореживания.

v0.8.0 (2026-12-13, см. [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md)): безопасное хранение и очистка по CLI (`retention plan|archive|artifacts`, dry-run по умолчанию) —завершённые миссии архивируются из живой очереди через 90 дней или при превышении 200, с компактным индексом и архивом, проверенным по SHA-256; заблокированные/в работе никогда не трогаются— и инвентарь артефактов APK/MSIX/ZIP/EXE по хешу/размеру/возрасту, где удаляются только точные дубликаты или проверенные архивные копии, с манифестом; заменённые версии только сообщаются, а единственная копия неприкосновенна.

v0.7.0 (2026-12-13, см. [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md)): ворота проверяемых доказательств —отчёт, связанный по SHA-256, и запись выполненного теста (`test_evidence`, журнал перехеширован) для подачи и для завершения; legacy-миссия больше не проходит по заявлению; проверяющий отличен от производителя, держателя аренды и подавшего; освобождения по находкам—, гигиена контекста (ограниченный/компактный список с объявленным пропуском, история и журнал с потолком, старт без дубликатов) и preflight пакетов Xbox/Windows/Android (`workflow_package_preflight` и CLI `package-check`), отделяющий то, что проверяет сервер, от доказательства на конечном устройстве с доказательствами. Продакшен остаётся на v0.6.0 до проверенного передеплоя.

v0.6.0 (2026-12-13, см. [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md)): проверенная совместимость с GemBridge v0.12.0 от mingzi206-gh (MIT) и процесс companion в продакшене вместо Python, с той же очередью и без повторного сопряжения клиентов.

## Раньше (v0.5.0, сводка очереди в одном вызове)

v0.5.0 (2026-12-13, см. [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md)): `workflow_queue_brief` сводит очередь в одном вызове для клиентов вроде Gemini —точные подсчёты, компактные записи с объявленным пропуском под жёстким бюджетом байтов, истёкшие аренды, готовый Markdown и ровно одно человеческое решение за ход— с необязательным встроенным здоровьем маршрута и CLI `queue-brief`. Только чтение: никогда не заявляет и не отправляет учётные данные.

## Раньше (v0.4.0, полный паритет + подключённая экосистема + устойчивость)

v0.4.0 (план одобрен 2026-12-13, см. [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md)): 5 политик экосистемы уже работают на настоящей очереди (`workflow_ops_observe` и CLI `ecosystem-eval`, только чтение без `--apply`), автоматическое восстановление истёкших аренд с льготой 5 мин и попытками с событием (на третьем отскоке блокировка `B-SIN-ACTIVIDAD`) и стойкий анти-шум между перезапусками. Единственный companion дома: Python был удалён 2026-12-13 с предварительной резервной копией.

v0.3.1 (глубокий анализ 2026-12-13, см. [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md)): идемпотентное заявление с `operation_id` (повтор после потерянного ответа не заявляет вторую миссию), долговечное сохранение с fsync + резервной копией `.bak` и восстановлением от повреждения, замок с владельцем и восстановлением сирот, и `route-check`, отличающий здоровый маршрут от сервиса в 5xx.

| Пакет | Что решает |
|---|---|
| `internal/server` | MCP-сервер JSON-RPC 2.0 по stdio: 51 инструмент `workflow_*`, режимы read/write/mixed, ворота доказательств, делегирование |
| `internal/missionqueue` | Пакетная очередь с машиной состояний, персистентность JSON schema v2, ревизия, переносимый замок, связанное переоткрытие |
| `internal/companion` | Очередь S/M/L с арендой, heartbeat, блокировками `B-*` и проверяющим, отличным от производителя |
| `internal/contexttools` | Селектор контекста, профиль CSV, контрольные точки diff/rollback, возобновление сессии + CLI |
| `internal/delegatetools` | Делегирование zero-wait: prepare, компактный status, report с потолком байтов |
| `internal/batchtools` | Claims validate, evidence pack, prompt render с живыми именами |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard, схема CSV, аудит claims, ссылки, DOI, десятичные |
| `internal/quotatools` / `internal/p1tools` | Профили по фазам, invoice, delta read, индекс восстановления, календарь квот |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run, readiness fail-closed, квитанции доставки, сцепленные хешем |
| `internal/templates` / `internal/blockerinbox` | 13 общих шаблонов и ящик блокировок |
| `internal/notas` | Связанные Markdown-заметки: уникальный ID, `[[id]]`, шаблоны по типу, метки, битые/осиротевшие ссылки, обратные ссылки и сгенерированный индекс (идеи zk, собственный код MIT) |
| `internal/features` / `internal/evidence` / `internal/quota` | Вложения, критерии, зависимости, квитанции SHA-256, квота fail-closed |
| `internal/ecosystem` | Улучшения экосистемы v0.3.0: честное зажигание, переназначение проверок, сдерживание S/M/L одно решение, анти-шум тишина без новостей, лёгкая стартовая память ([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | Сводка очереди в одном вызове: точные подсчёты, объявленный пропуск, бюджет байтов, единственное решение |
| `internal/packagecheck` | Preflight пакетов Xbox/Windows/Android: идентичность, растущая версия, артефакт и активы по хешу; доказательство на устройстве отдельно с доказательствами |
| `internal/routehealth` | Проверка публичного маршрута с повторами, backoff с джиттером и классификацией отказов; пустой ответ — не зависший сервис ([инцидент 2026-12-13](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | Один бинарник: MCP-сервер (по умолчанию), синтетические `version`, `demo` и `ecosystem`, CLI `context`, `route-check` публичного маршрута с повторами и backoff |

Только стандартная библиотека Go: ноль внешних зависимостей.

## Использование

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

Демо создаёт синтетическую миссию, производитель заявляет её, прилагает хешированные доказательства, а другой проверяющий закрывает её. Ожидаемый вывод (JSON): миссия `M-demo`, состояние `terminada`, разные производитель и проверяющий и квитанция SHA-256 доказательств.

## Проверка

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[CI зелёный на GitHub Actions]
```

Тесты покрывают: полный жизненный цикл, производителя, который не может проверить себя, занятую аренду и heartbeat, блокировку без кода, отклонённую, порядок S → M → L, квитанции доказательств и квоту fail-closed.

## Паритет с Python-companion

Полный паритет достигнут в v0.2.0 и проверен тестами в каждом пакете. Живая матрица находится в [docs/paridad-companion.md](docs/paridad-companion.md), а документация Python-companion живёт в `docs/companion-python/`. Каждая новая версия GemBridge или Python-companion просматривается и портируется параллельно.

## Английская сводка

Go-companion для GemBridge от Lucas Mateo Tabares Franco, в полном паритете с Python-companion: 50 MCP-инструментов workflow по stdio JSON-RPC 2.0, очередь миссий с воротами проверяемых доказательств (отчёт, связанный хешем, плюс запись выполненного теста, другой проверяющий), preflight пакетов Xbox/Windows/Android, отделяющий серверные проверки метаданных от доказательства на устройстве, делегирование zero-wait, учёт квот, инструменты контекста и шаблоны ops. Только стандартная библиотека, один бинарник. Сам GemBridge — от mingzi206-gh (MIT); этот companion следует оригинальной ветке и никогда не трогает продакшен без явных приказов.

## Лицензия

MIT. Автор: Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh (MIT).
