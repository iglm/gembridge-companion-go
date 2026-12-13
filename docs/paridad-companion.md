# Paridad con gembridge-companion (Python)

Meta: todo lo del companion Python, reimplementado en Go por piezas, cada
pieza con prueba. Esta matriz es la fuente de verdad del avance; una fila
solo pasa a "hecho" con prueba en CI que lo demuestre.

| Capacidad del companion Python | Módulo Python | Estado en Go |
|---|---|---|
| Cola de misiones, estados y transiciones | `mission_queue` | Hecho v0.1.0: `internal/companion` |
| Lease, heartbeat y reclamo | `mission_queue`, `ops_runtime` | Hecho v0.1.0: lease + heartbeat |
| Bloqueos codificados B-* e inbox | `blocker_inbox` | Parcial: bloqueo codificado; inbox pendiente |
| Evidencia y recibos con hash | `quality_tools`, `features` | Hecho v0.1.0: `internal/evidence` |
| Verificador distinto del productor | `quality_tools` | Hecho v0.1.0: regla en `Verify` |
| Cuotas y presupuesto fail-closed | `quota_tools`, `p1_tools` | Hecho v0.1.0: `internal/quota` |
| Plantillas de misión | `mission_queue/templates_generic` | Pendiente |
| Herramientas de contexto (selector, CSV, diff/rollback, sesión) | `context_tools` | Pendiente |
| Delegación entre agentes | `delegate_tools` | Pendiente |
| Inspector y salud del sistema | `inspector_tools`, `ops_patterns` | Pendiente |
| Lotes y compuertas de entrega | `batch_tools` | Pendiente |
| Servidor MCP | `server.py` | Pendiente: primero núcleo medido, transporte después |
| Frontera de privacidad y proveedores | docs + pruebas | Pendiente: ver SECURITY.md |

## Orden de migración propuesto

1. Núcleo de cola, evidencia y cuotas (v0.1.0, este repositorio).
2. Persistencia local con el mismo formato de datos que usa la casa,
   probada contra fixtures sintéticos.
3. Plantillas, inbox de bloqueos y herramientas de contexto.
4. Transporte MCP y comparación medida contra el companion Python:
   arranque, memoria, latencia y concurrencia con la misma carga sintética.
5. Decisión de Lucas con números: migrar por piezas, convivir o archivar.

## Reglas del proyecto

- Sin tocar producción GemBridge ni sus emparejamientos.
- Sin credenciales, datos privados ni rutas locales en el repositorio.
- Solo biblioteca estándar hasta que una dependencia demuestre ser necesaria.
- Productor distinto de verificador, también para este código.
