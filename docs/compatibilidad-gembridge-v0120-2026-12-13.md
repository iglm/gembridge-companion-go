# Compatibilidad con GemBridge v0.12.0 (companion Go v0.6.0)

Fecha: 2026-12-13. GemBridge es obra de mingzi206-gh, licencia MIT.
Este companion es de Lucas Mateo Tabares Franco, licencia MIT.

## Qué cambió aguas arriba (v0.11.3 -> v0.12.0, commit d1f0a65b1)

- Rendimiento: gzip seguro para SSE, precalentamiento en lifespan,
  `structuredContent` configurable (`auto|always|never`): en `auto` se
  omite la duplicación para clientes web en la nube y se conserva para
  el hub MCP local.
- Herramientas macro de una sola ronda (directorio/búsqueda/lectura/git),
  verificación con reversión automática si las pruebas fallan.
- Endurecimiento: 31 reglas de enmascaramiento de claves, OCR Windows,
  frontera Git/rg y red del hub.

## Qué exige eso a este companion

- Nada en el protocolo de la cola: el hub local sigue recibiendo
  `structuredContent`, que este servidor ya emite junto al texto JSON.
  Por eso no se retira: retirarlo rompería el hub, no lo aceleraría.
- Mismos flags de arranque que el companion Python
  (`--state-dir`, `--workspace`), mismo `queue.json` schema v2: el
  cambio de proceso no pide códigos ni emparejamientos nuevos.
- v0.6.0 marca esta compatibilidad verificada y pasa a ser el proceso
  companion en producción, sustituyendo al Python.

## Verificación

- Pruebas Go completas en el servidor de despliegue.
- Arranque stdio real contra copia de la cola: initialize,
  tools/list (47 herramientas) y lectura de resumen de cola.
- Tras el despliegue: proceso Go visible, `/mcp` público 401 sin auth,
  OAuth 200, emparejamientos y cola intactos antes/después.
