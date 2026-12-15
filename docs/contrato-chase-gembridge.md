# Contrato Chase ↔ GemBridge v1 (chase-gembridge-v1)

[Español](contrato-chase-gembridge.md) · [English](contrato-chase-gembridge.en.md)

Contrato compartido entre `iglm/chase` e `iglm/gembridge-companion-go`.
GemBridge es la mano externa disciplinada de Chase; Chase sigue
100 % local y capaz solo si GemBridge no existe o cae.

## Archivos (workspace conjunto, carpeta `encargos/`)

| Archivo | Quién | Regla |
|---|---|---|
| `<ID>.md` | Chase | Encargo inmutable con `contrato: chase-gembridge-v1`, rutas permitidas y formato de entrega |
| `<ID>.lease.json` | Gemini | Reclamo atómico `O_EXCL`, 30 min, heartbeat cada 10 min; lease vigente nunca se roba |
| `<ID>.resultado.md` | Gemini | Entrega con `## Qué se hizo`, `## Evidencia`, `## Qué falta y riesgos` |
| `<ID>.verificacion.md` | Chase | Veredicto mecánico a 0 tokens: `verificada` o `rechazada` con el faltante exacto |

## Dossier compacto (anti-quema de tokens)

Al reclamar (`claim`/`status`), GemBridge entrega el encargo más un
resumen de contrato de una línea: reglas inviolables, rutas y formato.
Nunca historial completo ni carpetas enteras. Lo que Chase ya
resolvió a 0 tokens no se rehace.

## Perímetro

- Solo `encargos/` e `informes/` del workspace conjunto.
- Sin shell arbitrario, sin cookies, sin credenciales en URL,
  sin escribir fuera de las rutas permitidas, sin editar el encargo.
- IDs validados (sin path traversal), escrituras atómicas,
  solo el dueño del lease hace heartbeat y entrega.
- Entrega verificada es final; rechazada puede reentregarse.

## Evidencia verificable (obligatoria)

En `## Evidencia`, una línea por archivo tocado:

```text
- sha256: <64 hex>  <ruta-relativa-al-workspace>
```

o, si no se tocó ningún archivo: `archivos_tocados: ninguno`.

## Verificación mecánica (ambos lados, 0 tokens)

GemBridge rechaza al entregar y Chase rechaza al verificar si:

1. falta el encabezado `## Evidencia` o el resultado es <200 bytes;
2. no hay líneas `sha256:` ni `archivos_tocados: ninguno`;
3. un hash no coincide con el archivo en disco, la ruta es absoluta,
   no existe o escapa del workspace (symlinks resueltos);
4. la entrega contiene un posible secreto (se reporta el tipo,
   nunca el valor);
5. quedan temporales del encargo sin limpiar (lado Chase);
6. no consta el lease de quién reclamó (lado Chase).

Productor ≠ verificador; la palabra final es del dueño.

## Degradación elegante

Sin `CHASE_GEMBRIDGE_URL`/`CHASE_SHARED_DIR`, con GemBridge caído o
con lease vencido, Chase no se cuelga: registra el estado, el
encargo espera o vuelve a `pendiente`, y sigue determinista local.
