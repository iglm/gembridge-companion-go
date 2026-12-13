# Cableado ecosistema + recuperación de leases — v0.4.0 (2026-12-13)

Autor: Lucas Mateo Tabares Franco. GemBridge es obra de mingzi206-gh
(MIT); este companion es el único de la casa (el Python se borró el
2026-12-13 con respaldo) y se actualiza a la par con la rama original.
Plan aprobado por Lucas el 2026-12-13 08:10 Bogotá (misión M-64).

## Qué cambió

Hasta v0.3.1 las 5 políticas de ecosistema eran lógica probada en
laboratorio: solo las corría la demo sintética. En v0.4.0 están
cableadas al camino operativo:

1. **Recuperación de lease vencido (P0).**
   `missionqueue.RecoverExpiredLeases(now, grace, maxAttempts)`:
   misión `en-curso` con lease vencido hace más de la gracia (5 min)
   vuelve a `lista`, limpia el lease, cuenta el intento
   (`lease_recoveries`) y deja evento `lease_expired_recovered` +
   entrada en `transition_log`. Al tercer rebote bloquea
   `B-SIN-ACTIVIDAD` con desbloqueo humano explícito. Nunca robo
   silencioso. El barrido corre dentro de la transacción de reclamo
   (`workflow_mission_next` con `claim=true`, resultados en
   `lease_recoveries`) y en `ecosystem-eval --apply`.
2. **Evaluador operativo.** `server.EvaluateEcosystem` deriva de la
   cola real trabajadores con misión lista, verificaciones
   pendientes, ráfaga entrante S/M/L, leases vencidos y resumen de
   cola, y corre ignición honesta (solo trabajadores autorizados
   explícitamente; `Autonomous=false` siempre), reasignación de
   verificaciones, contención con una sola decisión y pack de
   arranque bajo presupuesto. Sale en `workflow_ops_observe`
   (campo `ecosystem`) y en el CLI nuevo:

   ```bash
   gembridge-companion-go ecosystem-eval --state-dir ~/.gembridge-companion
   gembridge-companion-go ecosystem-eval --state-dir ~/.gembridge-companion --apply --authorized claude-6,claude-7
   ```

   Sin `--apply` es solo lectura y no registra anti-ruido (para no
   suprimir la alerta real). Con `--apply` recupera leases y
   persiste el estado anti-ruido.
3. **Anti-ruido persistente.** `ecosystem.NoiseFilter.Save` /
   `LoadNoiseFilter`: estado JSON atómico (temporal + fsync +
   rename, 0600) en `<state-dir>/ecosystem-noise.json`. Un reinicio
   ya no re-anuncia hechos conocidos; archivo corrupto es error,
   nunca reseteo silencioso.

## Verificación

`gofmt` limpio, `go vet ./...` OK, `go test -count=1 ./...` OK en
los 20 paquetes (pruebas nuevas: recuperación a lista, bloqueo al
tercer rebote, anti-ruido tras reinicio simulado, reclamo que
recupera lease vencido y re-reclama, `ops_observe` con ecosistema).
CLI verificado: `version` → 0.4.0, `ecosystem-eval` sobre estado
vacío responde resumen y pack. Producción GemBridge intacta, sin
emparejamientos tocados, sin PR aguas arriba, sin claves en chat ni
en el repo.

## Lo que sigue sin cablear (honesto)

- La ignición sigue necesitando un humano que pegue el prompt: no
  hay despertador autónomo y no se finge.
- Cobertura de `server`/`evidence` sigue baja (P1 del análisis).
- La ruta de salida de las cuentas Muse (M-61) sigue cortando;
  operar desde el servidor/túnel hasta vía alterna aprobada.
