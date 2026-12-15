# Cableado Chase ↔ GemBridge ↔ Gemini (en vivo)

Chase deja encargos grandes como archivos en `encargos/` del workspace
GemBridge (`CHASE_SHARED_DIR` del lado Chase). Gemini, conectado por
GemBridge, los trabaja sin mensajero humano con la herramienta MCP
`workflow_chase_encargos`:

1. `list` (read): encargos y estado; `only_pending=true` = reclamables.
2. `claim` (write): lease atómico de 30 minutos; un lease vigente
   nunca se roba; el vencido se reclama. Devuelve el encargo completo.
3. `heartbeat` (write): solo quien reclamó renueva, cada ~10 minutos.
4. `deliver` (write): solo quien reclamó entrega, con sección de
   evidencia verificable (mínimo 200 bytes). Queda `<id>.resultado.md`.
5. Chase verifica mecánicamente solo al listar encargos (0 tokens) y
   escribe `<id>.verificacion.md`: verificada o rechazada con el
   faltante exacto. Productor ≠ verificador; palabra final del dueño.

Seguridad: IDs validados (sin path traversal), sin shell, sin rutas
del llamador, escrituras atómicas dentro de `encargos/`, entrega
verificada es final y la rechazada puede reentregarse.

Contrato completo: [contrato-chase-gembridge.md](contrato-chase-gembridge.md).
