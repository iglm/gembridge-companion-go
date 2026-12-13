# Retención y limpieza segura (v0.8.0, 2026-12-13)

Pregunta de Lucas: ¿las misiones y los APK se van a guardar
infinitamente, o se limpia esa basura? Respuesta honesta de la
auditoría: el historial por misión (100 eventos) y el log de
transiciones (500) ya tenían tope desde v0.7.0, pero las
**misiones completadas vivían para siempre en la cola viva** y los
**artefactos (APK/MSIX/ZIP/EXE) no tenían inventario ni política**.
Eso queda acotado así, sin borrar datos únicos a ciegas.

## Qué crecía sin tope

| Qué | Antes | Ahora |
|---|---|---|
| Misiones `terminada` en cola viva | infinitas | archivo tras 90 días o al superar 200 completadas (configurable) |
| Historial por misión | tope 100 (v0.7.0) | igual, con `history_dropped` declarado |
| Log de transiciones | tope 500 (v0.7.0) | igual |
| Artefactos APK/MSIX/ZIP/EXE | sin inventario | inventario por hash/tamaño/edad + dry-run |
| Paquetes de evidencia | sin política | entran al inventario como ZIP; única copia nunca se borra |

## Misiones: archivar, no borrar

```bash
gembridge-companion-go retention plan    --state-dir DIR   # dry-run, no toca nada
gembridge-companion-go retention archive --state-dir DIR   # dry-run
gembridge-companion-go retention archive --state-dir DIR --apply
```

- Solo `terminada` puede archivarse. Bloqueadas, en curso, listas,
  en preparación y en verificación están protegidas siempre.
- Política por defecto: `--archive-after-days 90`,
  `--max-completed 200` (0 apaga cada regla).
- Al aplicar: el registro completo va a
  `DIR/archive/missions-<fecha>.json` (nunca sobrescribe), se
  re-lee y se verifica por SHA-256 y conteo, se agrega una línea
  compacta por misión a `DIR/archive/index.jsonl` (id, título,
  fechas, hash de evidencia, ruta de archivo, motivo) y solo
  entonces sale de la cola viva. Si algo falla antes, la cola
  queda intacta.

## Artefactos: dry-run por defecto

```bash
gembridge-companion-go retention artifacts --root DIR [--root DIR2]
gembridge-companion-go retention artifacts --root DIR --apply --manifest limpieza.jsonl
```

- Inventario por streaming SHA-256 (APK/MSIX/APPX/ZIP/EXE/MSI/AAB),
  con tamaño y edad. Symlinks se saltan.
- Candidatos a borrado, solo dos motivos:
  `duplicate_exact` (mismo hash; se conserva la copia más nueva y
  se re-verifica al borrar) y `archived_copy_verified` (hash
  presente en un índice/manifiesto que el operador aporta con
  `--archived-index`).
- Versiones superadas (mismo producto, hash distinto) se
  **reportan**, nunca se borran solas: una versión vieja puede ser
  la única que instala en un aparato concreto.
- Cada borrado re-hashea el archivo justo antes, exige estar bajo
  una raíz declarada y queda en el manifiesto JSONL con hash,
  bytes, motivo y copia conservada. Única copia = intocable.

## Límites

- La retención no corre sola: es CLI del operador (o de un cron
  que el operador configure). Producción no se redesplegó con
  v0.8.0 en esta misión.
- Archivar misiones no borra sus artefactos ni viceversa; el
  puente es el hash de evidencia en el índice.
- El índice compacto crece una línea por misión archivada: es el
  registro permanente buscable, no basura.
