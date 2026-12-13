# Rotación de respaldos y presupuesto de tamaño (v0.9.0, 2026-12-13)

## Problema medido

El 2026-12-13 el directorio de estado de producción
(`.gembridge-companion/`) acumulaba **428 archivos
`queue.json.bak-*`, 346.916.047 bytes**, creados por watchdogs y
operadores antes de cada barrido, sin ninguna poda. La cola viva
pesaba 1.151.114 bytes: los respaldos eran ~300 veces la cola.

## Política de rotación

Conservar, como máximo:

- los **20** respaldos más recientes;
- el más reciente de cada uno de los últimos **14 días**;
- el más reciente de cada una de las últimas **8 semanas** ISO.

Peor caso: ~42 archivos. Todo lo demás se archiva comprimido en
`archive/queue-backups-<stamp>.tar.gz` con manifiesto JSONL de
SHA-256 por archivo; el archivo se re-lee y se verifica contra el
manifiesto **antes** de retirar cualquier original. Si la
verificación falla, no se borra nada. La cola viva y la copia única
de recuperación `queue.json.bak` nunca son candidatas.

Configurable por entorno sin recompilar:
`GEMBRIDGE_BACKUP_KEEP_RECENT`, `GEMBRIDGE_BACKUP_DAILY_DAYS`,
`GEMBRIDGE_BACKUP_WEEKLY_WEEKS` (0 apaga cada regla; las tres en 0
apagan la rotación).

## Dónde corre

- **Automático**: tras cada guardado exitoso de la cola
  (`SaveJSONUnlocked`), best effort: un fallo de poda nunca tumba el
  guardado ni la cola viva.
- **Manual / operador**:
  `gembridge-companion-go retention backups --state-dir DIR`
  (dry-run por defecto; `--apply` archiva y retira lo verificado).
- **Presupuesto**: `gembridge-companion-go retention budget
  --root DIR --max-bytes N` mide directorios y sale con código 2 si
  se supera el presupuesto, para chequeo semanal sin ruido: silencio
  si está dentro, reporte solo si se supera.

## Presupuesto semanal de la casa

Chequeo semanal de tamaños (cola, respaldos, artefactos, logs,
caché) con umbrales; solo se avisa si algo supera su presupuesto.
Umbrales iniciales: estado del companion 100 MB, artefactos
Android/Windows 500 MB, caché local 1 GB. La limpieza sigue siendo
con manifiesto y verificación; el chequeo nunca borra solo.

## Límites honestos

- Producción sigue en v0.6.0 hasta redespliegue verificado: la poda
  automática empieza a correr en el servidor cuando se despliegue
  v0.9.0. La limpieza inicial de los 428 se hizo con el mismo
  algoritmo y manifiesto, sin tocar la cola viva ni servicios.
- El archivo comprimido crece una vez por poda con exceso; los
  `queue-backups-*.tar.gz` viejos entran al inventario de artefactos
  de v0.8.0 y se reportan como superados, no se borran solos.
- La rotación acota respaldos de cola; no sustituye la retención de
  misiones completadas ni la limpieza de artefactos de v0.8.0.
