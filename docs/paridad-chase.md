# Super actualización de paridad con Chase (v0.14.2, Chase v0.37.0 tanda 2, GemBridge v0.12.5)

El companion queda a la par de Chase como complemento: **planifica y
verifica**; la ejecución vive en Chase. Todo es determinista y de solo
lectura: sin shell, sin red, sin secretos y sin escrituras. Chase sigue
completo sin GemBridge; esto es una mano externa opcional.

Herramienta nueva: `workflow_chase_parity` (51 herramientas en total).

| Acción | Qué hace | Origen en Chase |
|---|---|---|
| `capabilities` | Mapa de paridad y frontera dura (lo que nunca cruza) | todo |
| `swarm_plan` | Descompone en subagentes con roles, detecta dependencias (serie) y retiene lo consecuente para el dueño | M-296/M-299 |
| `filita_plan` | Cola FIFO tipo persona, tandas de 12, acuse «ando terminando esta misión» y atajo rápido local | M-300 |
| `local_model` | Modelo local recomendado por RAM, probado en español, motor propio sin Ollama | M-280/M-281 |
| `auxiliaries` | Mapa de 11 clases auxiliares, local primero | M-291/M-292 |
| `chainlog_verify` | Verifica cadena de hashes JSONL y raíz Merkle; detecta edición, borrado y reordenamiento | M-301 |
| `panel_llm` | Cómo decidir por trabajo sobre el panel mensual, sin precios congelados | M-294/M-295 |
| `reasoning_format` | Bloque «🧠 Pensamientos» con secretos redactados | M-290 |

## Guardarraíles

- Máximo 12 subtareas por tanda; el techo real es el presupuesto diario
  comprobado por adelantado, no un cupo fijo de subagentes.
- Lo consecuente (borrar, enviar, pagar, publicar, firmar) nunca corre
  dentro del enjambre: vuelve para confirmación del dueño, una por una.
- Quien produce no se aprueba: oposición y control de calidad son roles
  distintos de ejecución.
- Solo viajan huellas: nunca contenido personal ni de campo en cadena
  pública; el anclaje OpenTimestamps es opt-in y gratis.
- Verdad de la casa: Chase sí usa IA, extremadamente eficientemente,
  con manos locales a 0 tokens y modelo solo donde aporta lenguaje.

## Ejemplo

```json
{"action": "swarm_plan", "ram_gb": 16,
 "tasks": ["revisa el costo", "busca el riesgo", "propón la salida"]}
```

Responde el anuncio de despliegue, trabajadores según capacidad del
equipo, tandas con rol por subtarea y lo retenido para el dueño.

## v0.13.0 — paridad Chase v0.22.3 / GemBridge v0.12.3

Acciones nuevas: `local_tools_60` (M-304, 60 herramientas en 12 familias), `smart_queue` (M-311), `offline_plan` (M-315), `biz_trading` (M-316, trading solo paper), `bacteriano` (M-258), `never_return` (M-317/M-318/M-319: oro, documento e imagen sin devolver trabajo) y `freedom` (M-320: perfiles frecuente/abierto/profundo con tope diario duro). Sigue planificando y verificando en solo lectura; la ejecución vive en Chase.

## v0.14.0 — paridad Chase v0.37.0 tanda 2

Chase 0.37.0 (commit `5364cf09923323513607212e1b3331ac2e6c2a8a`) cableó la tanda 2 al
binario y al desktop: núcleos `desktopbackend`/`nucleo`, router
determinista a 0 tokens y rutas desktop locales con token, solo
Linux en esta etapa. El companion lo espeja en solo lectura con
`workflow_chase_parity action=tanda2`: perfil aislado
(personal/finca/trabajo), diff por líneas (tope 500 líneas por
texto), mini-app fertilizante (kg/ha × ha), contraste WCAG
(AA texto normal ≥ 4.5) y modo ligero por RAM (≤4 GB: contexto
8000, concurrencia 1, sin animaciones/miniaturas/precarga), más
el mapa de rutas desktop locales (notas, preview, memoria,
proyecto, perfil). `capabilities` declara `chase_version`
0.37.0 y `chase_commit` exacto. Honesto, como Chase: hardware/
motor real, keystore Android y firma siguen bloqueados o
cancelados; el companion no los finge ni ejecuta nada.

## v0.14.1 — paridad declarada GemBridge v0.12.4 (2026-12-18)

GemBridge upstream llegó a v0.12.4 (deduplicación de `workspace_context` entre sesiones Web-AI efímeras y carga automática de contexto ambiental apagada por defecto, `TASK_GATEWAY_AUTO_LOAD_CONTEXT=off`). El companion no gobierna ese contexto: solo actualiza la paridad declarada (`gembridge_version` 0.12.4 en `capabilities` y en la descripción MCP, con test) y la toolchain Go 1.22 → 1.24. Sin cambios de comportamiento ni de herramientas: siguen siendo 51.
## v0.14.2 — paridad declarada GemBridge v0.12.5 (2026-12-22)

GemBridge upstream llegó a v0.12.5 con corrección de seguridad GHSA-4x66-75p8-cfrc, modo Pure MCP Hub Router, batching 1-RTT y correcciones de red/SQLite. El companion solo actualiza la paridad declarada (`gembridge_version` 0.12.5, companion 0.14.2) y su test; sin cambios de comportamiento ni de herramientas.
