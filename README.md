<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.24-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.24">
  <img src="https://img.shields.io/badge/estado-v0.14.2--gembridge--v0.12.5-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>Español</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Perfil de Lucas Mateo Tabares Franco</a></p>

# gembridge-companion-go

Companion en **Go** para GemBridge, de **Lucas Mateo Tabares Franco**.
Proyecto independiente y público con **paridad completa** frente al companion
Python (`iglm/gembridge-companion` v0.5.1): **51 herramientas MCP
`workflow_*`**, cola de misiones con compuerta de evidencia, delegación
zero-wait, cuotas, contexto, checkpoints y ops, en un binario único y solo
biblioteca estándar. Se actualiza a la par con la rama original de GemBridge
(obra de **mingzi206-gh**, licencia MIT) y con el companion Python.

**Frontera dura:** el código de este repositorio no se conecta solo a
producción ni contiene credenciales o datos privados; desplegarlo es
decisión del operador con respaldo reversible. Tampoco ejecuta comandos
ni controla consola, escritorio o celular (`allow_shell: false`): valida
registros y archivos, y la ejecución real ocurre en la máquina o
dispositivo del productor. Todo el código y los ejemplos son sintéticos.

## Arquitectura en una mirada

```mermaid
flowchart LR
    A[Cliente IA] --> B[GemBridge MCP]
    B --> C[Companion Go - experimental]
    C --> D[Cola de misiones<br/>lease + heartbeat]
    C --> E[Bloqueos codificados B-*]
    C --> F[Evidencia SHA-256]
    C --> G[Verificador distinto<br/>del productor]
    C --> H[Cuotas fail-closed]
```

## Qué incluye hoy (v0.14.2, compatible con GemBridge v0.12.5 y Chase v0.37.0 tanda 2)

v0.14.2 (2026-12-22): paridad declarada con GemBridge v0.12.5. Aguas arriba, v0.12.5 corrige GHSA-4x66-75p8-cfrc con listas positivas exactas por subcomando, añade modo Pure MCP Hub Router (`--hub-only`), batching 1-RTT y correcciones de red/SQLite. El companion no gobierna esas rutas: actualiza `gembridge_version` 0.12.5 y su versión a 0.14.2, sin cambios de herramientas.

v0.14.1 (2026-12-18): paridad declarada con GemBridge v0.12.4
(upstream `mingzi206-gh/GemBridge`, MIT): `capabilities` y la
descripción MCP declaran `gembridge_version` 0.12.4. Aguas arriba,
v0.12.4 apaga por defecto la carga automática de contexto ambiental
(`TASK_GATEWAY_AUTO_LOAD_CONTEXT=off`); eso lo gobierna la
configuración de GemBridge, no el companion, cuyo comportamiento no
cambia. Toolchain Go 1.22 → 1.24 (sin dependencias externas: solo
biblioteca estándar) y conteo de herramientas corregido a 51 en las
instrucciones de Windows y las notas de release.

v0.14.0 (2026-12-17): paridad con Chase v0.37.0 tanda 2 cableada
(commit `5364cf09923323513607212e1b3331ac2e6c2a8a`) — nueva acción
`workflow_chase_parity action=tanda2` en solo lectura: perfiles
aislados personal/finca/trabajo, diff por líneas, mini-app
fertilizante, contraste WCAG, modo ligero por RAM y mapa de
rutas desktop locales con token; `capabilities` declara versión
y commit exactos de Chase. Detalle:
[docs/paridad-chase.md](docs/paridad-chase.md) /
[EN](docs/paridad-chase.en.md).

v0.12.0 (2026-12-16): super actualización de paridad con Chase —
`workflow_chase_parity` planifica y verifica en solo lectura: swarm y
subagentes con roles, filita tipo persona, modelo local por RAM sin
Ollama, mapa de auxiliares, verificación chainlog/Merkle, panel LLM
mensual y pensamientos visibles con secretos redactados. Detalle:
[docs/paridad-chase.md](docs/paridad-chase.md) /
[EN](docs/paridad-chase.en.md).

v0.10.0 (2026-12-15): mano externa segura de solo lectura `workflow_external_hands` — inspección de archivos del workspace, diagnóstico de red y lectura web acotada, anti-SSRF, sin shell/cookies/credenciales y sin tocar OAuth/emparejamientos. Detalle: [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md). v0.9.1 (2026-12-13): las 48 herramientas declaran las cuatro anotaciones MCP (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) como booleanos explícitos según su comportamiento real, requisito de directorios MCP como M8ven; listo para el próximo despliegue, producción sigue en v0.9.0 hasta redesplegar verificado. v0.9.0 (2026-12-13, ver
[docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md)):
rotación automática de respaldos `queue.json.bak-*` tras cada
guardado —20 recientes + 1 diario por 14 días + 1 semanal por
8 semanas; el exceso se archiva comprimido con manifiesto SHA-256
verificado antes de retirar originales; cola viva y copia de
recuperación intocables; configurable por entorno— más CLI
`retention backups` (dry-run por defecto) y `retention budget`
(presupuesto de bytes por directorio, salida 2 si se supera) para
chequeo semanal sin ruido. Medido en producción: 428 respaldos,
346.916.047 bytes acumulados sin poda.

v0.8.0 (2026-12-13, ver
[docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md)):
retención y limpieza segura por CLI (`retention plan|archive|artifacts`,
dry-run por defecto) —las misiones completadas se archivan fuera de la
cola viva tras 90 días o al superar 200, con índice compacto y archivo
verificado por SHA-256; bloqueadas/en curso nunca se tocan— e inventario
de artefactos APK/MSIX/ZIP/EXE por hash/tamaño/edad donde solo se borran
duplicados exactos o copias archivadas verificadas, con manifiesto;
versiones superadas solo se reportan y la única copia es intocable.

v0.7.0 (2026-12-13, ver
[docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md)):
compuerta de evidencia verificable —reporte enlazado por SHA-256 y
prueba ejecutada registrada (`test_evidence`, log re-hasheado) para
someter y para completar; misión legacy ya no pasa declarada; verificador
distinto de productor, lease y quien sometió; exenciones por hallazgo—,
higiene de contexto (lista acotada/compacta con omisión declarada,
historial y log con tope, arranque sin duplicados) y preflight de
paquetes Xbox/Windows/Android (`workflow_package_preflight` y CLI
`package-check`) que separa lo que valida el servidor de la prueba en
dispositivo final con evidencia. Producción sigue en v0.6.0 hasta
redespliegue verificado.

v0.6.0 (2026-12-13, ver
[docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md)):
compatibilidad verificada con GemBridge v0.12.0 de mingzi206-gh (MIT) y
proceso companion en producción en lugar del Python, con la misma cola
y sin reemparejar clientes.

## Antes (v0.5.0, resumen de cola en una llamada)

v0.5.0 (2026-12-13, ver
[docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md)):
`workflow_queue_brief` resume la cola en una sola llamada para clientes
como Gemini —conteos exactos, entradas compactas con omisión declarada
bajo presupuesto duro de bytes, leases vencidos, Markdown listo y
exactamente una decisión humana por turno— con salud de ruta opcional
integrada y CLI `queue-brief`. Solo lectura: nunca reclama ni envía
credenciales.

## Antes (v0.4.0, paridad completa + ecosistema cableado + resiliencia)

v0.4.0 (plan aprobado 2026-12-13, ver
[docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md)):
las 5 políticas de ecosistema ya corren sobre la cola real
(`workflow_ops_observe` y CLI `ecosystem-eval`, solo lectura sin
`--apply`), recuperación automática de leases vencidos con gracia
de 5 min e intentos con evento (al tercer rebote, bloqueo
`B-SIN-ACTIVIDAD`), y anti-ruido persistente entre reinicios.
Companion único de la casa: el Python se borró el 2026-12-13 con
respaldo previo.

v0.3.1 (análisis profundo 2026-12-13, ver
[docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md)):
reclamo idempotente con `operation_id` (reintentar tras respuesta perdida
no reclama una segunda misión), guardado durable con fsync + respaldo
`.bak` y recuperación ante corrupción, lock con dueño y recuperación de
huérfanos, y `route-check` que distingue ruta sana de servicio en 5xx.

| Paquete | Qué resuelve |
|---|---|
| `internal/server` | Servidor MCP JSON-RPC 2.0 por stdio: 51 herramientas `workflow_*`, modos read/write/mixed, compuerta de evidencia, delegación |
| `internal/missionqueue` | Cola de tandas con máquina de estados, persistencia JSON schema v2, revisión, lock portable, reapertura enlazada |
| `internal/companion` | Cola S/M/L con lease, heartbeat, bloqueos `B-*` y verificador distinto del productor |
| `internal/contexttools` | Selector de contexto, perfil CSV, checkpoints diff/rollback, resume de sesión + CLI |
| `internal/delegatetools` | Delegación zero-wait: prepare, status compacto, report con tope de bytes |
| `internal/batchtools` | Claims validate, evidence pack, prompt render con nombres vivos |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard, esquema CSV, auditoría de claims, enlaces, DOI, decimales |
| `internal/quotatools` / `internal/p1tools` | Perfiles por fase, invoice, delta read, índice de recuperación, calendario de cuotas |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run, readiness fail-closed, recibos de entrega encadenados por hash |
| `internal/templates` / `internal/blockerinbox` | 13 plantillas genéricas e inbox de bloqueos |
| `internal/notas` | Notas Markdown enlazadas: ID único, `[[id]]`, plantillas por tipo, etiquetas, enlaces rotos/huérfanas, backlinks e índice generado (ideas de zk, código propio MIT) |
| `internal/features` / `internal/evidence` / `internal/quota` | Adjuntos, criterios, dependencias, recibos SHA-256, cuota fail-closed |
| `internal/ecosystem` | Mejoras de ecosistema v0.3.0: ignición honesta, reasignación de verificaciones, contención S/M/L una decisión, anti-ruido silencio sin novedad, memoria liviana de arranque ([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | Resumen de cola en una llamada: conteos exactos, omisión declarada, presupuesto de bytes, decisión única |
| `internal/packagecheck` | Preflight de paquetes Xbox/Windows/Android: identidad, versión creciente, artefacto y assets por hash; prueba en dispositivo separada con evidencia |
| `internal/routehealth` | Chequeo de ruta pública con reintentos, backoff con jitter y clasificación de fallos; respuesta vacía no es servicio colgado ([incidente 2026-12-13](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | Binario único: servidor MCP (defecto), `version`, `demo` y `ecosystem` sintéticos, `context` CLI, `route-check` de ruta pública con reintentos y backoff |

Solo biblioteca estándar de Go: cero dependencias externas.

## Uso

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

La demo crea una misión sintética, la reclama un productor, adjunta evidencia
con hash y la cierra un verificador distinto. Salida esperada (JSON): misión
`M-demo`, estado `terminada`, productor y verificador diferentes y recibo
SHA-256 de la evidencia.

## Verificación

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[CI verde en GitHub Actions]
```

Las pruebas cubren: ciclo de vida completo, productor que no puede
verificarse a sí mismo, lease ocupado y heartbeat, bloqueo sin código
rechazado, orden S → M → L, recibos de evidencia y cuota fail-closed.

## Paridad con el companion Python

Paridad completa alcanzada en v0.2.0 y verificada por pruebas en cada
paquete. La matriz viva está en
[docs/paridad-companion.md](docs/paridad-companion.md) y la documentación
del companion Python vive en `docs/companion-python/`. Cada versión nueva
de GemBridge o del companion Python se revisa y se porta a la par.

## English summary

Go companion for GemBridge by Lucas Mateo Tabares Franco, at full parity
with the Python companion: 50 MCP workflow tools over stdio JSON-RPC 2.0,
mission queue with a verifiable-evidence gate (hash-bound report plus
executed-test record, distinct verifier), package preflight for
Xbox/Windows/Android separating server metadata checks from on-device
proof, zero-wait delegation, quota
accounting, context tools and ops patterns. Standard library only, single
binary. GemBridge itself is by mingzi206-gh (MIT); this companion tracks
the original branch and never touches production without explicit orders.

## Licencia

MIT. Autor: Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh (MIT).
