# Chase ↔ GemBridge ↔ Gemini live wire

Chase leaves big assignments as files in the GemBridge workspace
`encargos/` dir (`CHASE_SHARED_DIR` on the Chase side). Gemini,
connected through GemBridge, works them with no human messenger via
the MCP tool `workflow_chase_encargos`:

1. `list` (read): assignments and state; `only_pending=true` = claimable.
2. `claim` (write): atomic 30-minute lease; a live lease is never
   stolen, an expired one can be reclaimed. Returns the full assignment.
3. `heartbeat` (write): only the holder renews, every ~10 minutes.
4. `deliver` (write): only the holder delivers, with a verifiable
   evidence section (200 bytes minimum). Writes `<id>.resultado.md`.
5. Chase verifies mechanically on its own when listing assignments
   (0 tokens) and writes `<id>.verificacion.md`: verified, or rejected
   with the exact missing piece. Producer != verifier; owner decides.

Safety: validated IDs (no path traversal), no shell, no caller paths,
atomic writes inside `encargos/`, verified delivery is final and a
rejected one may be redelivered.

Full contract: [contrato-chase-gembridge.en.md](contrato-chase-gembridge.en.md).
