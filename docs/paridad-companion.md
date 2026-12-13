# Paridad con gembridge-companion (Python)

Meta cumplida en v0.2.0: todo lo del companion Python
(`iglm/gembridge-companion` v0.5.1) reimplementado en Go, solo biblioteca
estándar, cada pieza con pruebas. Una fila solo pasa a "hecho" con prueba
que lo demuestre.

| Capacidad del companion Python | Módulo Python | Estado en Go |
|---|---|---|
| Cola de misiones, estados y transiciones | `mission_queue` | Hecho: `internal/missionqueue` (schema v2, revisión, persistencia JSON atómica, lock portable, reapertura enlazada, bloqueo legacy tolerante) |
| Lease, heartbeat y reclamo | `mission_queue`, `ops_runtime` | Hecho: reclamo FIFO por dueño/assignee_ref, heartbeat con lease, `mission_ref` sha256 |
| Bloqueos codificados B-* e inbox | `blocker_inbox` | Hecho: `internal/blockerinbox` + inbox markdown |
| Evidencia y recibos con hash | `quality_tools`, `features` | Hecho: `internal/evidence`, `internal/features`, compuerta de entrega mecánica |
| Verificador distinto del productor | `quality_tools` | Hecho: completar y rechazar exigen verificador ≠ productor |
| Cuotas y presupuesto fail-closed | `quota_tools`, `p1_tools` | Hecho: `internal/quotatools`, `internal/p1tools`, `internal/quota` |
| Plantillas de misión | `mission_queue/templates_generic` | Hecho: `internal/templates` (13 plantillas) |
| Herramientas de contexto (selector, CSV, diff/rollback, sesión) | `context_tools` | Hecho: `internal/contexttools` + CLI `context` |
| Delegación entre agentes | `delegate_tools` | Hecho: `internal/delegatetools` (prepare/status/report zero-wait) |
| Inspector y salud del sistema | `inspector_tools`, `ops_patterns` | Hecho: `internal/inspectortools`, `internal/opspatterns` |
| Lotes y compuertas de entrega | `batch_tools` | Hecho: `internal/batchtools` (claims, evidence pack, prompt render) |
| Ops runtime (observación, watchdog dry-run, recibos encadenados) | `ops_runtime` | Hecho: `internal/opsruntime` |
| Servidor MCP | `server.py` | Hecho: `internal/server`, JSON-RPC 2.0 stdio, **46 herramientas `workflow_*`** con mismos nombres, descripciones, esquemas y modos de acceso read/write/mixed |
| Frontera de privacidad y proveedores | docs + pruebas | Hecho: `SECURITY.md`, privacy guard, docs en `docs/companion-python/` |

## Actualización a la par con la rama original

Este companion se actualiza a la par con GemBridge y con el companion
Python: cada versión nueva aguas arriba se revisa, se porta lo que aplique
a Go en este repositorio y se verifica con pruebas antes de adoptarla.
Producción nunca se toca desde aquí sin orden expresa de Lucas.

## Reglas del proyecto

- Sin tocar producción GemBridge ni sus emparejamientos.
- Sin credenciales, datos privados ni rutas locales en el repositorio.
- Solo biblioteca estándar hasta que una dependencia demuestre ser necesaria.
- Productor distinto de verificador, también para este código.
- Crédito: GemBridge es obra de mingzi206-gh (MIT); este es un companion
  de la casa de Lucas Mateo Tabares Franco, reimplementado en Go.
