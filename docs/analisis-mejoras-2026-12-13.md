# Análisis profundo de mejoras — gembridge-companion-go (2026-12-13)

Autor: Lucas Mateo Tabares Franco. GemBridge es obra de mingzi206-gh (MIT);
este companion es independiente, no toca producción y se actualiza a la par
con la rama original. Análisis hecho leyendo el código local completo
(14 937 líneas Go, 20 paquetes internos, 117 funciones Test tras esta
revisión), corriendo `go vet`, `go test -cover` y `go test -race`, y
contrastando con el incidente real de ruta externa del 2026-12-13
(`docs/incidente-ruta-externa-2026-12-13.md`).

## Veredicto en una frase

La base es sólida —paridad completa de 46 herramientas, compuerta de
entrega, verificador distinto, cuotas fail-closed—, pero el companion
tenía tres huecos de la clase que ya nos mordió en producción: un reclamo
con respuesta perdida podía reclamar una segunda misión, el guardado de
la cola no era durable ante un corte, y un lock huérfano bloqueaba todo
para siempre. Esos tres quedaron arreglados y probados en v0.3.1. El
hueco grande que queda no es de código suelto sino de cableado: las
políticas de ecosistema existen como funciones puras probadas, pero solo
las ejercita la demo sintética, no el camino operativo.

## Evidencia de partida

- Cobertura por paquete (antes de esta revisión): ecosystem 94,7 %,
  quota 100 %, inspectortools 91,6 %; los flojos eran server 30,9 %,
  evidence 25,0 % y missionqueue 60,3 %. El paquete que más importa
  operativamente —el servidor MCP— es el menos probado.
- `internal/ecosystem` solo se invocaba desde `cmd/.../main.go` con datos
  sintéticos; ningún handler del servidor lo usa. Ignición honesta,
  reasignación de verificaciones, contención, anti-ruido y memoria
  liviana están probadas como lógica, no aplicadas como comportamiento.
- Las transiciones ya tenían idempotencia (`operation_id`) y CAS
  (`expected_revision`), pero el reclamo (`workflow_mission_next` con
  `claim=true`) no: si la respuesta se perdía tras confirmar el
  servidor —exactamente el incidente del 2026-12-13—, reintentar
  reclamaba la siguiente misión en silencio. Doble reclamo de verdad.
- `SaveJSONUnlocked` hacía WriteFile + Rename sin fsync, con temporal
  nombrado solo por PID y avanzando `Revision` antes de escribir: un
  corte podía dejar cola rasgada o revisión en memoria distinta del
  disco, y `LoadJSONUnlocked` fallaba duro ante JSON corrupto.
- `FileLock` era O_EXCL sin dueño ni caducidad: si el proceso moría con
  el lock tomado, toda operación de cola moría en timeout de 5 s para
  siempre. Además el unlock borraba el archivo sin comprobar propiedad.
- `routehealth.Probe` declaraba saludable cualquier respuesta HTTP,
  incluido un 503: confundía «la ruta responde» con «el servicio está
  bien», justo la distinción que el incidente enseñó a hacer.
- `Serve` (stdio MCP) salía con código 0 y en silencio si una línea
  superaba el buffer de 16 MiB: el cliente veía un servidor que muere
  sin error JSON-RPC.
- Una misión `en-curso` con lease vencido nunca vuelve a `lista`:
  `nextReady` solo mira `lista` y `workflow_ops_observe` solo marca el
  atasco. El lease vencido hoy es un callejón, no una recuperación.

## Ejecutado en v0.3.1 (interno, reversible, probado)

1. **Reclamo idempotente.** `workflow_mission_next` acepta
   `operation_id` y `ttl_seconds` (antes ni siquiera estaban en el
   esquema; el TTL del reclamo era fijo y sin clamp). Reintentar con el
   mismo `operation_id` devuelve la misión ya reclamada con
   `idempotent_replay: true` en vez de reclamar otra. TTL acotado a
   60–86 400 s, igual que heartbeat. Prueba:
   `TestClaimIdempotentReplayNoDoubleClaim`.
2. **Guardado durable con recuperación.** Temporal único, fsync del
   archivo antes del rename atómico, fsync del directorio después,
   copia `.bak` del último guardado bueno y `Revision` que solo avanza
   tras rename exitoso. Si el archivo principal está corrupto, la carga
   cae al `.bak` (como máximo una revisión atrás) en vez de brickear
   toda operación. Prueba: `TestSaveBackupAndCorruptRecovery`.
3. **Lock con dueño y recuperación de huérfanos.** El lock lleva token
   de dueño, el unlock solo borra su propio lock, permisos 0600, y un
   lock con más de 60 s se reclama como huérfano (las transacciones son
   ciclos cortos de JSON; 60 s es generoso). Prueba:
   `TestFileLockStaleRecovery`.
4. **Ruta vs servicio.** Un 5xx ahora clasifica `http_error`, no
   saludable, con guía «falla del lado del servicio, no corte de
   salida». Prueba: `TestProbeHTTP500IsServiceErrorNotHealthy`.
5. **Error visible en stdio.** Línea demasiado larga o ilegible emite
   error JSON-RPC -32700 y sale con código 1, no en silencio.

Verificación: `gofmt` limpio, `go vet ./...` OK, `go test -count=1 ./...`
OK en 20 paquetes, `go test -race` OK en server/missionqueue/companion,
build y demo smoke OK. Divergencia deliberada de paridad: dos argumentos
nuevos opcionales en `workflow_mission_next`; el companion Python debería
adoptarlos a la par en su siguiente revisión.

## Propuestas priorizadas (no ejecutadas; necesitan diseño o palabra)

### P0 — Cablear el ecosistema al camino operativo
Hoy las 5 políticas son demo. El paso que más valor da: un evaluador
periódico determinista (CLI `ecosystem --state-dir` leyendo la cola real
o handler de solo lectura) que emita ignición honesta, reasignaciones y
contención sobre datos vivos, con anti-ruido persistente entre corridas
(hoy el NoiseFilter vive en memoria y olvida al reiniciar). Sin esto,
«mejoras de ecosistema» es una promesa probada en laboratorio.
Costo M, riesgo bajo si nace en solo lectura/observe.

### P0 — Recuperación de lease vencido con gracia
Barrido que devuelva a `lista` (con evento registrado y contador de
intentos) toda misión `en-curso` cuyo lease venció hace más de una
gracia configurable, o la bloquee `B-SIN-ACTIVIDAD` si ya rebotó N
veces. Hoy el atasco solo se observa. Riesgo a diseñar: trabajador vivo
pero desconectado más allá del lease → doble trabajo; por eso gracia +
intentos + evento, nunca robo silencioso. Costo S/M.

### P1 — Cobertura del servidor y fuzzing de entradas
Server 30,9 % es el punto débil: tabla de pruebas por handler (46
herramientas, camino feliz + rechazo), fuzz de `Handle` con JSON-RPC
malformado y de `parseQueue` con JSON corrupto/versiones. La clase de
fallo que más duele es entrada rara, no camino feliz. Costo M.

### P1 — Recibo de reclamo y métricas operativas
Que el reclamo devuelva revisión + lease + operation_id como recibo que
el cliente persiste antes de trabajar, y contadores persistentes
(reclamos, replays idempotentes, locks huérfanos reclamados,
recuperaciones .bak, 5xx de ruta) legibles sin modelo. Sin métricas,
cada incidente se diagnostica desde cero, como pasó hoy. Costo S/M.

### P1 — Crecimiento acotado del estado
`transition_log` y eventos por misión crecen sin límite dentro del
mismo JSON que se reescribe entero en cada transacción: con 84
misiones ya se notó en producción. Compactación con archivo histórico
encadenado por hash (el patrón ya existe en recibos) y rotación de
`.bak`. Costo M.

### P2 — Lecturas sin lock exclusivo y catálogo más barato
`loadQueue` toma el mismo lock exclusivo que las escrituras: lectores
se serializan con escritores. Snapshot de solo lectura con revisión
permite leer sin bloquear. Y el catálogo de 46 herramientas cuesta
tokens en cada sesión: los perfiles por fase ya existen; falta medir y
publicar el ahorro real por fase en el README. Costo S/M.

## Rechazado con motivo

- **PR a GemBridge aguas arriba por el incidente de ruta:** el corte era
  de salida de las cuentas, no del servicio; un PR no arregla ese tramo.
- **Reescribir la cola en SQLite u otro motor:** cero dependencias es
  una virtud de despliegue; el JSON con fsync + .bak + lock con dueño
  cubre la escala real (decenas de misiones). Revisitar solo si la cola
  pasa de miles o hay escritores concurrentes reales.
- **Despertar autónomo fingido:** la ignición honesta con
  `Autonomous=false` es correcta; prometer despertar sin mecanismo real
  rompe confianza. El companion avisa y prepara; no finge.

## Cómo comprobar lo ejecutado

```bash
go vet ./... && go test -count=1 ./...
go test -race ./internal/server/ ./internal/missionqueue/ ./internal/companion/
go run ./cmd/gembridge-companion-go version   # 0.3.1
go run ./cmd/gembridge-companion-go route-check
```

Estado: v0.3.1 local verificado; producción GemBridge intacta, sin
emparejamientos tocados y sin PR aguas arriba.
