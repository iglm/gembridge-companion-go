# Coordinación entre agentes — reglas y auditoría (2026-12-13)

Autor: Lucas Mateo Tabares Franco. GemBridge es obra de mingzi206-gh
(licencia MIT); este companion es la capa de coordinación de la casa.

## Límites del entorno que estas reglas respetan

- `allow_shell: false`: ningún agente abre shell libre desde GemBridge.
  La ejecución ocurre donde cada agente trabaja; el companion valida
  registros, no ejecuta comandos.
- Sin acceso directo a systemd ni control de escritorio/consola desde
  aquí. Nada de estas reglas promete despertar agentes dormidos: la
  ignición honesta sigue vigente (un aviso accionable, sin fingir
  autonomía).

## Auditoría del flujo (qué ya existía, qué se colaba)

Ya existía y funciona: reclamo de misión con lease e idempotencia
(`operation_id`), recuperación de leases vencidos, bloqueo codificado
(`reason` / `unblocked_by` / `advances_while_blocked`), resultado
estructurado (`diff` / `tests` / `risks` / `next_step`), compuerta de
entrega con entregables declarados y verificador distinto del dueño.

Huecos encontrados:

1. **Sin concesiones de archivos en el companion.** El lease cubre la
   misión, no los archivos: dos misiones distintas podían editar el
   mismo archivo a la vez y pisarse sin que nadie lo detectara (pasó
   el 2026-12-13 con dos misiones sobre este mismo repo). El tablero
   `collab_board` de GemBridge principal tiene concesiones, pero el
   companion no las validaba.
2. **Handoffs en texto libre.** `findings` y notas aceptaban cualquier
   forma; un agente podía parar sin decir archivos tocados, pruebas,
   riesgos ni siguiente paso, y el estado se perdía con la sesión.
3. **Bloqueo ambiguo representable fuera de la transición.** La
   transición a `bloqueada` ya exigía los tres campos, pero no había
   un validador compartido reutilizable por handoffs y reportes.
4. **Verificador solo contra el dueño.** La regla productor ≠
   verificador no cubría explícitamente a quien envió a verificación
   cuando difiere del dueño.

## Qué se implementó

Paquete nuevo `internal/coordination` (puro, sin efectos secundarios,
solo biblioteca estándar), sin tocar los archivos que otra misión
estaba editando en paralelo:

- `Registry.Claim/Release/Holder`: concesión exclusiva de rutas por
  agente y misión, con TTL, normalización de rutas (rechaza absolutas
  y escapes `../`), solape por archivo o por directorio (`ruta/`),
  conflicto explícito que nombra al titular y su vencimiento, y
  liberación solo por el titular.
- `ValidateHandoff`: exige `mission_id`, `agent`, `files_touched`,
  `tests_run`, `risks` y `next_step`; el error lista todos los campos
  faltantes de una vez. «Sin pruebas» o «sin riesgos» se escriben
  explícitos, nunca se omiten.
- `ValidateBlocker`: causa, quién desbloquea y qué sigue avanzando,
  los tres obligatorios y reutilizables fuera de la transición.
- `CheckVerifier`: el verificador debe diferir de productor, dueño y
  remitente a verificación; identidad vacía nunca pasa.

Pruebas en `internal/coordination/coordination_test.go`: solape entre
agentes, expiración y liberación, escapes de ruta, handoff incompleto,
bloqueo ambiguo y auto-verificación.

Pendiente de cableado (siguiente paso, no hecho aquí para no pisar la
misión paralela de evidencia/paquetes): exponer concesiones e handoff
como herramientas `workflow_*` en `internal/server` y persistir el
registro junto a la cola. Hasta ese cableado, la regla opera como
contrato validado por pruebas y por este documento.

## Cómo opera cada agente desde ahora

1. **Antes de editar** archivos relevantes: reclamar concesión de las
   rutas exactas (o del directorio) para su misión. Si hay conflicto,
   no editar: coordinar, esperar liberación/vencimiento o trabajar en
   un carril separado y decirlo.
2. **Al parar, delegar o enviar a verificación:** dejar handoff
   completo (archivos, pruebas con resultado, riesgos, siguiente
   paso) y liberar las concesiones.
3. **Al bloquearse:** bloqueo explícito con causa, quién desbloquea y
   qué sigue avanzando; nada de «quedó pendiente» sin dueño.
4. **Al cerrar:** productor, dueño y remitente no verifican su propia
   misión; verifica otro agente contra la evidencia registrada.
5. **Estados y evidencias** viven en la cola y en los reportes del
   workspace, no en el chat: si no está registrado, no pasó.
