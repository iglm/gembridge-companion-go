# Auditoría de evidencia y preflight de paquetes (v0.7.0, 2026-12-13)

Autor: Lucas Mateo Tabares Franco. Licencia: MIT.
GemBridge es obra de mingzi206-gh (MIT); este companion es independiente.

## Frontera del entorno

`allow_shell: false` y sin control directo de consola/escritorio desde
aquí. Nada de lo siguiente ejecuta comandos, instala paquetes ni maneja
una Xbox, un PC o un celular: el servidor valida registros y archivos;
la ejecución real ocurre en la máquina o dispositivo del productor y
vuelve como evidencia enlazada por SHA-256.

## Huecos encontrados en el flujo anterior (v0.6.0)

1. **Misión legacy sin entregables pasaba sola.** `validateDelivery`
   devolvía `ok: true, legacy: true` si la misión no declaraba
   entregables: cierre con diff/tests declarados en texto, sin artefacto
   ni hash.
2. **Reporte y hash opcionales.** `result.report` y
   `result.report_sha256` solo se comprobaban si venían; omitirlos no
   bloqueaba el sometimiento.
3. **Pruebas declaradas, no ejecutadas.** `result.tests` era texto libre:
   "todo verde" pasaba igual que un registro real de `go test ./...`.
4. **Verificador solo distinto del dueño.** La identidad es declarada;
   nada impedía verificar con alias del productor (`" Producer "`),
   ni que verificara quien tenía el lease o quien sometió la misión.
5. **Exención genérica de hallazgos.** Cualquier `verifier_note` no vacía
   eximía todos los hallazgos blocker/major abiertos, sin decir cuáles
   ni por qué.
6. **Contexto inflado.** `workflow_mission_list` devolvía todas las
   misiones con historial completo y el log global de transiciones en
   cada respuesta; cada heartbeat agregaba un evento al historial;
   historial y log crecían sin tope.
7. **Artefactos grandes cargados enteros.** La compuerta leía cada
   entregable completo en memoria (y el privacy guard también): un
   APK/MSIX grande era riesgo de OOM en el servidor.
8. **Sin validación previa de paquetes.** Identidad de tienda, versión
   creciente, assets y prueba en dispositivo real se descubrían tarde,
   en la consola o en certificación.

## Qué cambió (v0.7.0)

### Compuerta de evidencia verificable

- Someter a verificación exige: entregables declarados existentes y con
  hash coincidente; `result.report` igual al entregable de reporte
  declarado; `result.report_sha256` presente y re-hasheado en servidor;
  y `result.test_evidence` con al menos una prueba ejecutada
  `{command, exit_code: 0, log_path?, output_sha256?}`. Si hay
  `log_path`, el log debe existir en el workspace y re-hashear al
  `output_sha256` declarado. Una prueba con `exit_code != 0` no pasa.
- Misión legacy sin entregables: ya no pasa sola. Debe enlazar
  `result.report` + hash + `test_evidence`; ese reporte se valida como
  entregable declarado.
- Al completar se **re-ejecuta la compuerta** contra el resultado
  registrado: una misión que entró a verificación antes de esta regla,
  o cuyos archivos cambiaron, no cierra con validación vieja.
- Verificador distinto de productor, dueño del lease y quien sometió
  (`submitted_by` registrado al someter), con comparación insensible a
  mayúsculas y espacios.
- Hallazgos blocker/major abiertos: exención explícita por hallazgo,
  `waivers: [{finding_id, reason}]` con motivo sustantivo, registrada
  en el historial. La nota genérica ya no exime.
- La ruta de delegación (`workflow_delegate_report`) pasa por la misma
  compuerta: el reporte delegado lleva `report`, `report_sha256` y
  `test_evidence`.
- Entregables binarios/grandes se hashean por streaming; el escaneo de
  privacidad por líneas se omite declarado en binarios, y los textos
  sobre 16 MiB se rechazan en vez de cargar memoria sin límite.
- Compatibilidad: resultados viejos sin `test_evidence` siguen cargando
  (la cola no se rompe); quedan marcados en la verificación mecánica y
  no pueden completar hasta re-someter con evidencia enlazada.

### Higiene de memoria/contexto

- `workflow_mission_list`: página acotada (`limit` defecto 200, máx.
  1000; `offset`), conteo exacto `matched_total` y `omitted` declarado,
  forma `compact` sin historial/parámetros, y sin arrastrar el log
  global de transiciones en cada respuesta.
- Heartbeat ya no escribe evento en el historial: el lease es el
  registro. Historial por misión acotado a 100 eventos (se conserva el
  de creación; `history_dropped` declara la poda) y log global de
  transiciones acotado a las últimas 500.
- Paquete de arranque: reglas y punteros duplicados se deduplican y los
  punteros se acotan a 50 con omisión declarada, bajo el mismo
  presupuesto duro de bytes.

### Preflight de paquetes Xbox/Windows/Android

- Nueva herramienta MCP `workflow_package_preflight` (48 en total) y CLI
  `package-check <metadata.json>`, paquete `internal/packagecheck`.
- Servidor valida: plataforma, formato de identidad (Android
  `applicationId` en minúsculas; identidad de tienda
  letras/dígitos/puntos/guiones), publisher presente, versión `x.y.z`
  estrictamente creciente y `version_code` creciente, artefacto con
  nombre/bytes/SHA-256, y assets requeridos por plataforma con tamaño
  mínimo, hash y icono cuadrado.
- Dispositivo final ejecuta: instalar, abrir, flujo principal,
  persistencia tras reinicio y, según plataforma, navegación con mando
  y zona segura de TV (Xbox) o desinstalar/reinstalar y apertura sin
  conexión (Android/Windows). Cada chequeo vuelve con
  `evidence_sha256`; un "passed" declarado sin hash no cuenta.
- Resultado separado en dos etapas: `server_ok` (metadatos) y
  `device_ok` (prueba reportada del dispositivo), con
  `ready_for_submission` solo cuando ambas pasan. Los mínimos de
  assets son piso de la casa para cazar faltantes temprano, no
  sustituyen las reglas de certificación de cada tienda.

## Verificación

- `go vet ./...` y `go test ./...` en verde (21 paquetes internos),
  con pruebas nuevas de compuerta, legado, alias de verificador, lista
  compacta, poda de historial, dedupe de arranque y preflight.
- Smoke CLI: `version`, `demo` (48 herramientas), `ecosystem`,
  `queue-brief` y `package-check` con metadatos sintéticos Xbox
  (`server_ok: true`, etapa `device-proof`, salida 2 por chequeos de
  dispositivo debidos).
- CI de GitHub Actions sobre el commit publicado.

## Límites que siguen abiertos

- La identidad de productor/verificador sigue siendo declarada en esta
  capa; enlazarla al principal autenticado (cliente OAuth) pertenece a
  GemBridge, no al companion por stdio. La compuerta impide alias
  obvios y auto-aprobación registrada, no suplantación deliberada.
- Un `test_evidence` sin `log_path` sigue siendo un registro declarado
  (comando + exit_code). La forma fuerte es con log enlazado por hash;
  el verificador distinto sigue siendo la segunda línea.
- El preflight valida metadatos declarados, no abre el MSIX/APK ni
  comprueba la firma del paquete ni la identidad contra Partner
  Center/Google Play en línea. Eso sigue siendo paso del operador en
  la tienda y en el dispositivo.
- Producción sigue en v0.6.0 hasta redespliegue verificado con respaldo
  reversible; esta versión no se desplegó automáticamente.
