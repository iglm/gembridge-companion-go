# Aprobaciones acotadas y reanudación sin truncar tareas

- **Fecha:** 2026-12-14
- **Autor:** Lucas Mateo Tabares Franco
- **Estado:** diseño y backlog. Este documento no implementa nada, no instala
  ninguna extensión y no automatiza ningún clic de aprobación.
- **Alcance:** companion de GemBridge (este repositorio) y su interacción con
  la cola de misiones y con las tarjetas de aprobación que presenta la
  plataforma anfitriona.

## 1. Problema que se quiere resolver

Una tarea larga que corre de noche, sin nadie mirando, puede quedar truncada
cuando en mitad del camino aparece una tarjeta de aprobación: nadie la
responde, la tarea se congela o vence, y a la mañana siguiente no siempre es
evidente si el trabajo quedó esperando una decisión humana, si se cayó, o si
simplemente dejó de avanzar. El costo real no es la espera: es perder el
contexto, repetir trabajo ya hecho o, peor, reanudar a ciegas una acción cuyo
contexto cambió mientras esperaba.

La respuesta tentadora —automatizar el clic de aprobación— se descarta de
forma explícita. Aprobar en nombre del humano sin que el humano decida
convierte una compuerta de seguridad en un trámite vacío y abre la puerta a
compras, envíos o cambios no revisados. Este diseño busca el efecto práctico
que sí se quiere (que la noche no se pierda) por la vía segura:

1. **Preaprobación acotada:** antes de la corrida nocturna, el humano aprueba
   por anticipado solo acciones concretas, previsibles, internas y
   reversibles, con alcance exacto y vencimiento.
2. **Permisos permanentes solo internos y reversibles:** lo permanente se
   reserva para operaciones internas de bajo riesgo; nunca para compras,
   pagos, envíos a terceros, borrados irreversibles ni credenciales.
3. **Cola visible y reanudable:** toda espera por aprobación queda registrada
   con su punto de reanudación (checkpoint), de modo que al decidir el humano
   la tarea continúa donde iba, sin repetir lo ya hecho y sin saltarse la
   verificación de que nada cambió.
4. **Registro auditable:** cada solicitud, decisión, vencimiento y reanudación
   deja un evento revisable, sin secretos.

## 2. Principios no negociables

- **Nunca se automatiza ni se «mejora» el clic de aprobación.** La decisión
  sigue siendo humana o viene de una preaprobación humana previa y acotada.
- **Fail-closed:** ante compra, pago, dato desconocido, destino desconocido,
  alcance ambiguo o cualquier campo que no se pueda verificar, la acción no
  se ejecuta: queda en espera o se rechaza. La duda nunca resuelve a favor de
  ejecutar.
- **Un permiso puntual no se amplía a uno general.** Aprobar «enviar este
  archivo a este destino» no autoriza «enviar archivos», ni el mismo destino
  mañana, ni otro archivo hoy. Cada ampliación exige una decisión nueva.
- **Alcance mínimo verificable:** sitio u origen, tipo de acción, chat o
  sesión, destino y contenido quedan atados en un solo registro; si algo de
  eso cambia, la aprobación anterior no sirve.
- **Un solo uso y con vencimiento:** toda aprobación (puntual o preaprobada)
  se consume una vez y expira. Nada queda «aprobado para siempre» salvo los
  permisos permanentes internos y reversibles definidos en la sección 5.
- **Sin secretos en el registro:** el `approval_id` es un identificador
  público de correlación, no una credencial. Ningún token, clave, cookie ni
  dato personal entra en el modelo, en los logs ni en el brief de la cola.

## 3. Modelo `pending_approval`

Registro que el companion crea cuando una acción necesita decisión humana y
todavía no la tiene (o cuando se registra una preaprobación para usarla más
tarde en la misma ventana autorizada).

| Campo | Tipo | Regla |
|---|---|---|
| `approval_id` | string (ULID o UUID) | Identificador de correlación **no secreto**. Sirve para deduplicar y auditar; conocerlo no autoriza nada. |
| `mission_id` | string | Misión o tarea dueña de la acción. |
| `scope.site` | string | Origen exacto (host u origen) donde ocurriría la acción; sin comodines. |
| `scope.action_type` | string | Tipo de acción de un catálogo cerrado (p. ej. `write_file`, `send_message`, `purchase`). Tipo desconocido = fail-closed. |
| `scope.chat_id` | string | Chat o sesión donde se pidió; una aprobación no salta de chat. |
| `scope.destination` | string | Destino exacto (repo, carpeta, destinatario, cuenta) en forma canónica. |
| `action_hash` | string (SHA-256) | Hash del JSON canónico de la acción completa **sin secretos**: alcance, destino, parámetros relevantes y resumen del contenido. Si la acción cambia, el hash cambia y la aprobación deja de aplicar. |
| `human_summary` | string | Resumen legible de qué se aprobaría, para mostrar en la tarjeta y en el brief. Sin datos privados innecesarios. |
| `risk_class` | enum | `interna_reversible`, `externa`, `compra_pago`, `irreversible`, `credenciales`. Las tres últimas nunca admiten permiso permanente ni preaprobación genérica. |
| `state` | enum | `pending`, `approved`, `rejected`, `expired`, `superseded`, `consumed`. |
| `created_at` / `expires_at` | timestamp | Ventana de validez corta y explícita; vencida, no se puede consumir. |
| `checkpoint_ref` | string | Referencia al checkpoint desde el que se reanuda (ruta o id interno), nunca una credencial. |
| `resume_step` | string | Paso exacto siguiente al aprobar, y paso alterno al rechazar. |
| `decided_at` / `decided_by` | timestamp / string | Cuándo y quién decidió (`human` o referencia a la preaprobación usada). |
| `decision_scope` | objeto | Alcance exacto que se aprobó; debe ser igual al solicitado, nunca mayor. |
| `reminder_count` / `next_reminder_at` | entero / timestamp | Control de recordatorios con cooldown (sección 7). |
| `supersedes` | string opcional | `approval_id` anterior reemplazado cuando la acción cambió y se pidió de nuevo. |

Invariantes del modelo:

- `decision_scope` ⊆ `scope` solicitado; cualquier intento de ampliarlo se
  rechaza y se registra como evento de auditoría.
- `consumed` es terminal y de un solo uso: consumir dos veces el mismo
  `approval_id` es un error, no una segunda ejecución.
- `expired`, `rejected` y `superseded` nunca reanudan la acción; solo pueden
  dar paso a una solicitud nueva, con `approval_id` nuevo.
- El `action_hash` se recalcula en el momento de consumir; si no coincide con
  el aprobado, fail-closed y nueva solicitud.

## 4. Flujo

1. **Preflight:** antes de una corrida larga o nocturna, el companion enumera
   las aprobaciones previsibles de las misiones en cola y las presenta en un
   solo lote al humano, cada una con su alcance exacto. Lo que el humano
   preaprueba queda registrado como `pending_approval` en estado `approved`
   con vencimiento y un solo uso; lo demás queda marcado para esperar.
2. **Checkpoint antes del paso sensible:** la misión avanza hasta justo antes
   de la acción que requiere aprobación, guarda checkpoint y solo entonces
   solicita o consume la aprobación. Nunca se pide aprobación «por si acaso»
   sin checkpoint desde el que reanudar.
3. **Consumo verificado:** al llegar el paso, se busca una aprobación vigente
   cuyo `scope` y `action_hash` coincidan exactamente. Si existe y no venció,
   se consume (un solo uso) y se ejecuta. Si no existe, se crea el
   `pending_approval`, la misión pasa a bloqueada por aprobación y el resto
   de la cola sigue avanzando con misiones que no dependan de esa decisión.
4. **Decisión humana:** aprobar reanuda desde el checkpoint tras reverificar
   hash, alcance y vencimiento; rechazar ejecuta el paso alterno (pausar,
   saltar el paso o cerrar la misión según lo definido en `resume_step`),
   nunca «reintentar hasta que aprueben».
5. **Vencimiento:** si nadie decide dentro de la ventana, la aprobación
   expira, la misión queda pausada visible (no congelada en silencio) y el
   brief lo muestra como espera vencida que requiere decisión nueva.

## 5. Reglas de confianza acotadas

- Una regla de confianza ata **sitio + tipo de acción + chat + destino**. Si
  falta cualquiera de los cuatro, no hay regla: se pide decisión puntual.
- Permiso permanente solo para `risk_class = interna_reversible` (p. ej.
  escribir en una carpeta de trabajo propia, leer estado, registrar logs).
  Compras, pagos, envíos a terceros, borrados irreversibles, cambios de
  permisos y credenciales quedan fuera siempre, sin excepción configurable.
- Toda regla permanente lleva fecha de creación, autor humano y revisión
  periódica; revocarla debe ser un paso único y con efecto inmediato.
- Ninguna regla se crea «porque el humano aprobó algo parecido antes»: la
  conversión de aprobación puntual en regla permanente es una decisión
  separada y explícita del humano, nunca automática ni inferida.

## 6. Fail-closed: cuándo no se ejecuta

La acción no se ejecuta y queda en espera (o se rechaza) si ocurre cualquiera
de estas condiciones:

- Es una compra, un pago o compromete dinero, y no hay aprobación humana
  puntual y vigente para ese `action_hash` exacto.
- El destino, el sitio, el tipo de acción o algún parámetro relevante es
  desconocido, nuevo o no está en el catálogo cerrado.
- El `action_hash` recalculado no coincide con el aprobado.
- La aprobación venció, ya se consumió, fue rechazada o quedó `superseded`.
- El alcance aprobado es menor que el necesario (no se «completa» solo) o
  alguien intenta ampliarlo.
- El checkpoint no existe, está corrupto o es de otra misión.
- Hay dos aprobaciones contradictorias para la misma acción: se espera
  decisión humana que resuelva, no se elige la favorable.

## 7. Deduplicación, cooldown y backoff

- **Deduplicación por `approval_id` y por `action_hash`:** si la misma
  solicitud llega dos veces (reintento, doble entrega, reinicio del companion
  a mitad de camino), se reconoce como la misma: una sola tarjeta, una sola
  decisión, una sola ejecución. La segunda entrega devuelve el estado ya
  registrado, no crea otra aprobación.
- **Cooldown de recordatorios:** recordar que algo espera aprobación sigue
  una cadencia con backoff (p. ej. primer recordatorio a los 30 minutos,
  luego 2 horas, luego en el brief de la mañana), con tope de recordatorios
  por aprobación. Nunca una ráfaga de tarjetas idénticas.
- **Backoff ante errores:** si consultar el estado de una aprobación falla,
  se reintenta con espera creciente y tope; al agotar los reintentos, la
  misión queda bloqueada visible con el error registrado, no en bucle.
- **Sin reintento de la acción sensible:** un fallo al ejecutar tras consumir
  la aprobación no re-consume ni re-pide automáticamente; queda registrado y
  la reanudación exige revisión, porque el estado real del destino pudo
  cambiar.

## 8. Brief de cola: bloqueada por aprobación ≠ congelada

El brief (resumen de estado que el companion expone) debe distinguir sin
ambigüedad:

| Señal | Bloqueada por aprobación | Congelada / sin avance |
|---|---|---|
| Estado de la misión | `bloqueada` con código `B-APROBACION` | `en_progreso` sin progreso reciente, o error |
| `approval_id` | presente, con `human_summary` y vencimiento | ausente |
| Checkpoint | presente y verificado | ausente, viejo o corrupto |
| Heartbeat | vivo: el companion sigue reportando espera | caído o sin reportar |
| Último progreso | detenido exactamente en el paso que espera decisión | detenido en un paso cualquiera, sin explicación |
| Siguiente acción | «decidir aprobación X» con su alcance | «investigar: sin heartbeat / sin progreso desde HH:MM» |

Campos mínimos del brief por misión en espera: `mission_id`, estado,
`approval_id`, `human_summary`, `expires_at`, antigüedad de la espera,
`checkpoint_ref`, último heartbeat, último progreso y siguiente acción
esperada del humano. Con eso, a la mañana siguiente se sabe en segundos qué
espera decisión, qué venció y qué se cayó de verdad.

## 9. Auditoría

- Registro append-only de eventos: `approval_requested`,
  `approval_preapproved`, `approval_approved`, `approval_rejected`,
  `approval_expired`, `approval_superseded`, `approval_consumed`,
  `resume_started`, `resume_verified`, `resume_failed`, `scope_widening_denied`.
- Cada evento lleva timestamp, `approval_id`, `mission_id`, `action_hash`,
  alcance y actor (`human`, `preapproval`, `system`), **sin secretos ni datos
  personales innecesarios**.
- Opcional pero recomendado: encadenar eventos con hash del evento anterior
  para detectar alteraciones del registro.
- El registro permite responder después: qué se aprobó, con qué alcance,
  cuándo, quién lo decidió, si se consumió una sola vez y desde qué
  checkpoint se reanudó.

## 10. Backlog concreto

1. **P0 — Modelo y persistencia:** implementar `pending_approval` con los
   campos e invariantes de la sección 3, persistido junto al estado de la
   cola para sobrevivir reinicios del companion.
2. **P0 — Consumo verificado de un solo uso:** búsqueda por alcance +
   `action_hash`, reverificación al consumir, fail-closed de la sección 6.
3. **P0 — Brief con distinción de estados:** campos de la sección 8 en la
   salida de estado del companion.
4. **P1 — Preflight nocturno:** enumeración de aprobaciones previsibles por
   lote y registro de preaprobaciones acotadas con vencimiento.
5. **P1 — Deduplicación y cooldown:** idempotencia por `approval_id` /
   `action_hash`, recordatorios con backoff y tope.
6. **P1 — Auditoría append-only:** eventos de la sección 9 con redacción de
   secretos y, si el costo es bajo, encadenamiento por hash.
7. **P2 — Reglas de confianza permanentes internas:** solo
   `interna_reversible`, con creación/revocación explícitas y revisión
   periódica.
8. **P2 — Reporte matutino de esperas:** resumen de aprobaciones decididas,
   vencidas y pendientes al cerrar la ventana nocturna.

## 11. Criterios de aceptación y pruebas

La implementación se considera aceptada solo si pasan, como mínimo, estas
pruebas (automatizables sin tocar servicios reales):

1. **Deduplicación:** entregar dos veces la misma solicitud crea un solo
   `pending_approval` y una sola ejecución tras aprobar.
2. **Un solo uso:** consumir dos veces el mismo `approval_id` ejecuta una
   sola vez; el segundo consumo es error registrado.
3. **Vencimiento:** una aprobación vencida no se puede consumir; la misión
   queda pausada visible y el brief la muestra como espera vencida.
4. **Hash distinto:** si la acción cambia tras aprobar (otro destino, otro
   contenido), el consumo falla cerrado y se exige solicitud nueva.
5. **Compra sin aprobación puntual:** una acción `compra_pago` sin aprobación
   humana vigente nunca se ejecuta, ni con regla permanente ni con
   preaprobación genérica.
6. **Dato desconocido:** destino o tipo de acción fuera del catálogo =
   fail-closed con evento de auditoría.
7. **No ampliación:** aprobar un alcance menor no habilita uno mayor; el
   intento de ampliación se deniega y se registra
   (`scope_widening_denied`).
8. **Reanudación tras reinicio:** con el companion reiniciado entre la
   solicitud y la decisión, aprobar reanuda desde el checkpoint sin repetir
   pasos ya hechos.
9. **Rechazo:** rechazar ejecuta el paso alterno definido y no vuelve a pedir
   la misma aprobación en bucle.
10. **Cooldown:** los recordatorios respetan la cadencia con backoff y el
    tope por aprobación; no hay ráfagas.
11. **Brief correcto:** una misión esperando aprobación se reporta como
    bloqueada por aprobación (con `approval_id`, vencimiento y checkpoint) y
    una sin heartbeat se reporta como congelada; nunca se confunden.
12. **Auditoría sin secretos:** ningún evento contiene tokens, claves,
    cookies ni datos personales; el `approval_id` aparece solo como
    correlación.
13. **Cola que sigue:** mientras una misión espera aprobación, las misiones
    independientes de la cola continúan; solo se detienen las dependientes.

## 12. Fuera de alcance

- Automatizar, simular o «mejorar» el clic de aprobación en cualquier
  interfaz.
- Instalar o ejecutar extensiones de terceros para aprobar en nombre del
  humano.
- Permisos permanentes para compras, pagos, envíos externos, borrados
  irreversibles o credenciales.
- Inferir confianza desde aprobaciones pasadas.

## 13. Crédito de ideas

Las ideas de reglas de confianza acotadas por sitio/acción/chat, fail-closed
ante compra o dato desconocido, deduplicación por identificador de
aprobación, cooldown/backoff, no ampliar un permiso puntual a uno general,
registro de actividad y estado de espera visible provienen de la cosecha del
proyecto `homieyangg/muse-auto-approve` (licencia MIT), tomadas **solo como
ideas**: no se copió código, no se instaló ni se ejecutó esa extensión, y el
diseño anterior las adapta a la vía segura de preaprobación acotada y cola
reanudable, sin automatizar ninguna aprobación.
