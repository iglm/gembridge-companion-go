# Chase ↔ GemBridge Contract v1 (chase-gembridge-v1)

[Español](contrato-chase-gembridge.md) · [English](contrato-chase-gembridge.en.md)

Shared contract between `iglm/chase` and `iglm/gembridge-companion-go`.
GemBridge is Chase's disciplined external hand; Chase stays 100 %
local and capable on its own if GemBridge is absent or down.

## Files (shared workspace, `encargos/` folder)

| File | Who | Rule |
|---|---|---|
| `<ID>.md` | Chase | Immutable assignment with `contrato: chase-gembridge-v1`, allowed paths and delivery format |
| `<ID>.lease.json` | Gemini | Atomic `O_EXCL` claim, 30 min, heartbeat every 10 min; a live lease is never stolen |
| `<ID>.resultado.md` | Gemini | Delivery with what was done, `## Evidencia`, gaps and risks |
| `<ID>.verificacion.md` | Chase | Mechanical 0-token verdict: `verificada` or `rechazada` with the exact gap |

## Compact dossier (anti token-burn)

On claim/status, GemBridge returns the assignment plus a one-line
contract summary: inviolable rules, paths and format. Never full
history or whole folders. What Chase already solved at 0 tokens is
not redone.

## Perimeter

- Only `encargos/` and `informes/` inside the shared workspace.
- No arbitrary shell, no cookies, no credentials in URLs, no
  writes outside allowed paths, no editing the assignment.
- Validated IDs (no path traversal), atomic writes, only the lease
  holder heartbeats and delivers.
- A verified delivery is final; a rejected one may be redelivered.

## Verifiable evidence (required)

Under `## Evidencia`, one line per touched file:

```text
- sha256: <64 hex>  <path-relative-to-workspace>
```

or, if no file was touched: `archivos_tocados: ninguno`.

## Mechanical verification (both sides, 0 tokens)

GemBridge refuses on deliver and Chase refuses on verify when:

1. the `## Evidencia` heading is missing or the result is <200 bytes;
2. there are no `sha256:` lines and no `archivos_tocados: ninguno`;
3. a hash does not match the file on disk, the path is absolute,
   missing, or escapes the workspace (symlinks resolved);
4. the delivery contains a possible secret (type reported, never
   the value);
5. assignment temp files were left behind (Chase side);
6. no lease records who claimed it (Chase side).

Producer ≠ verifier; the owner's word is final.

## Graceful degradation

Without `CHASE_GEMBRIDGE_URL`/`CHASE_SHARED_DIR`, with GemBridge
down or a lease expired, Chase never hangs: it records state, the
assignment waits or returns to `pendiente`, and local deterministic
work continues.
