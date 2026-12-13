# Herramientas de resumen de cola, salud de ruta y decisión única (v0.5.0)

Origen: el 2026-12-13 Gemini leyó la cola de GemBridge (84 misiones:
66 terminadas, 8 en lista, 3 en curso, 1 en verificación, 6 bloqueadas)
y la octava misión en lista quedó fuera de su respuesta por recorte de
tamaño. Listar todo y esperar que el cliente no recorte es el defecto;
la corrección es un resumen compacto en una sola llamada.

## Qué quedó

- **`workflow_queue_brief`** (herramienta MCP 47, solo lectura):
  conteos exactos por estado siempre, entradas compactas por estado
  (`max_per_status`, defecto 8), omisión declarada por sección y en
  total, presupuesto duro de bytes (`max_bytes`, defecto 12000) que
  recorta entradas —nunca conteos—, leases vencidos, Markdown listo
  para enviar y **exactamente una decisión humana** por turno
  (prioridad: lease vencido > bloqueada más antigua > verificación
  pendiente > lista que necesita humano; el resto va contado en
  `queued_decisions`, no en avalancha).
- **Salud de ruta integrada**: `include_route_health=true` agrega la
  sonda acotada de `routehealth` (sin credenciales, sin reclamos).
  Si la ruta no responde, esa pasa a ser la decisión única: esperar
  y reintentar lecturas con backoff, o aprobar vía alterna frontal.
  Nunca reiniciar GemBridge a ciegas ni re-reclamar.
- **CLI `queue-brief`**: mismo resumen desde terminal,
  `--state-dir`, `--max-per-status`, `--max-bytes`, `--markdown` y
  `--route-check`.

Ejemplo de finca: es el parte de la mañana en una hoja —cuántas
cuadrillas hay, en qué lote está cada una y la única decisión que
necesita al dueño hoy— en vez de entregar el libro completo y que
la última página se pierda en el camino.

## Verificación

- `internal/queuebrief`: conteos exactos con omisión declarada,
  presupuesto de bytes con 84 misiones, decisión única con cola de
  decisiones y cola vacía.
- `internal/server`: `workflow_queue_brief` en una llamada y registro
  de 47 herramientas con handler para todas.
- CI: vet, test, build, demo, ecosystem y smoke `queue-brief`.

Autor: Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh (MIT).
