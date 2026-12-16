# Super actualización de paridad con Chase (v0.12.0)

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
