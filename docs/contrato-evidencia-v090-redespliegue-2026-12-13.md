# Contrato de evidencia v0.9.0 en producción — aviso a Gemini y trabajadores

Desde el redespliegue del 2026-12-13, el companion que sirve producción
es `gembridge-companion-go` v0.9.0 (48 herramientas `workflow_*`,
incluida `workflow_package_preflight`). GemBridge principal sigue
v0.12.0. Crédito: GemBridge es obra de mingzi206-gh, licencia MIT;
companion de Lucas Mateo Tabares Franco.

## Qué cambia al someter una misión

- Someter exige entregables existentes con hash coincidente, `report`
  enlazado como entregable, `report_sha256` re-hasheado en servidor y
  `test_evidence` con al menos una prueba ejecutada
  `{command, exit_code: 0, log_path?, output_sha256?}`.
- El formato viejo sin `report_sha256`/`test_evidence` será rechazado.
- El verificador debe diferir de productor, dueño del lease y quien
  sometió. Las exenciones de hallazgos son por hallazgo, con motivo.
- Reclamar archivos antes de editar (concesiones), handoff con
  archivos/pruebas/riesgos/siguiente paso y bloqueos con causa, quién
  desbloquea y qué sigue avanzando.

## Retención y respaldos

- Misiones terminadas se archivan fuera de la cola viva tras 90 días o
  al superar 200 completadas, con índice compacto y hash de evidencia.
- Respaldos `queue.json.bak-*` rotan automáticamente tras cada
  guardado: 20 recientes + 1 diario/14 días + 1 semanal/8 semanas,
  con archivo comprimido y manifiesto SHA-256 verificado antes de
  retirar. La cola viva nunca se borra por rotación.

## Verificación del redespliegue (M-100)

- Binario servido v0.9.0, hub con 48 herramientas cacheadas.
- Público: `/mcp` 401 sin auth, OAuth 200, `/ui` 404.
- Emparejamientos intactos: 13 clientes, 11 grants, 18 tokens,
  0 códigos. Cola intacta: 84 misiones, revisión 1442→1443 por el
  refresco de herramientas.
- Respaldo reversible previo en el servidor
  (`backup-pre-companion-v090-20261213T182353Z`).
