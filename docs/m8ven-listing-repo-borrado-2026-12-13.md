# M8ven indexó el companion Python ya borrado (2026-12-13)

## Hecho verificado

- M8ven Trust Index publicó el listing `iglm/gembridge-companion` (grado C,
  "Emerging", sin hallazgos preocupantes) a partir del código Python leído el
  2026-12-09.
- Ese repositorio fue eliminado por orden de Lucas Mateo Tabares Franco el
  2026-12-13 y la API pública de GitHub responde 404 para
  `iglm/gembridge-companion`.
- El sucesor vigente es `iglm/gembridge-companion-go` (Go, MIT), en producción
  v0.9.0 el 2026-12-13, con 48 herramientas `workflow_*`.

## Vía de corrección en M8ven

- La disputa de hallazgos exige reclamar el listing (claim/login de
  publisher); no se conectó ninguna cuenta ni se dieron credenciales.
- La vía pública sin login que el propio sitio anuncia para repos que ya no
  existen es escribir a `support@m8ven.ai`.
- Texto listo para enviar (borrador en Gmail, no enviado sin visto bueno de
  Lucas sobre el texto exacto):

> Subject: Please remove/update listing iglm/gembridge-companion — repository deleted, successor is iglm/gembridge-companion-go
>
> Hi M8ven team,
>
> Your Trust Index listing for iglm/gembridge-companion
> (https://m8ven.ai/mcp/iglm/gembridge-companion) is based on the old Python
> repository, which I deleted on 2026-12-13. GitHub's public API now returns
> 404 for that repository.
>
> The maintained successor is iglm/gembridge-companion-go
> (https://github.com/iglm/gembridge-companion-go), a Go MCP server with 48
> workflow_* tools, currently v0.9.1.
>
> Please remove the stale listing or update it to point to the successor
> repository. I am not claiming the listing or connecting any account at this
> time.
>
> Thanks,
> Lucas Mateo Tabares Franco (github.com/iglm)

## Mejora aplicada en el companion Go (v0.9.1)

La sugerencia de M8ven era válida: faltaban anotaciones de herramientas.
Desde v0.9.1 las 48 herramientas declaran `readOnlyHint`,
`destructiveHint`, `idempotentHint` y `openWorldHint` como booleanos
explícitos según su comportamiento real (32 de lectura, 5 destructivas,
solo `workflow_queue_brief` puede salir a red con su sonda opcional de ruta).
Prueba `TestToolAnnotationsComplete` lo exige en CI. Producción sigue en
v0.9.0 hasta el próximo redespliegue verificado.
