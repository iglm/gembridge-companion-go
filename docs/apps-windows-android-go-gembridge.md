# Apps Windows y Android en Go + posibilidades GemBridge

**Autor:** Lucas Mateo Tabares Franco · **Fecha:** 2026-12-13 · **Estado:** capacidad probada en Windows y Android (APK firmado M-84)

## Qué quedó probado

- **Windows en Go, sin sufrir compilando:** `gembridge-companion-go` v0.6.0 se compiló cruzado desde Linux/CI a binario Windows amd64 de un solo archivo, sin dependencias, y se publicó como Release descargable:
  https://github.com/iglm/gembridge-companion-go/releases/download/v0.6.0/gembridge-companion-go-v0.6.0-windows-amd64.zip
- El ZIP trae `.exe`, instrucciones, licencia MIT y SHA256. Gmail bloquea ejecutables/comprimidos con ejecutable: la vía de entrega es **Release de GitHub con enlace directo**, no adjunto de correo.
- Cuenta de desarrollador Windows aprobada: habilita firmar/publicar apps y reducir bloqueos de SmartScreen. El dato de la cuenta no se guarda en repos.
- **Catálogo:** PDF con 100 programas Windows en Go que aprovechan los libros y repos de la casa (10 familias de 10), cada uno con base existente, usuario, funciones, ingreso posible y esfuerzo S/M/L. Primeros recomendados: Instalador Firmado Casa, GemBridge Companion Desktop, Biblioteca Lucas Mateo, Ácidos Húmicos Formulador y Café Costos Pro.

## Por qué Go para esto

1. **Compilación cruzada nativa:** `GOOS=windows GOARCH=amd64 go build` produce el `.exe` desde Ubuntu o CI, sin máquina Windows.
2. **Binario único:** sin intérprete, sin instalar dependencias en el PC del usuario; copiar y ejecutar.
3. **Solo biblioteca estándar cuando se puede:** menos superficie de ataque, builds reproducibles, CI simple (vet + tests + build + Release por tag `v*`).
4. **Mismo código, varias salidas:** CLI, servidor MCP por stdio, servicio siempre encendido y núcleo reutilizable para Android.
5. **Velocidad de iteración:** una idea de libro/repo pasa a programa instalable en el mismo ciclo, con pruebas antes de publicar.

## Android (APK) con la misma base

- La misma lógica Go puede empaquetarse como APK instalable directo en el celular (sideload firmado con clave propia) y, si se decide, publicarse después en tienda.
- Rutas según la app: núcleo Go + interfaz nativa delgada, o framework Go multiplataforma para UI compartida Windows/Android.
- Reglas: keystore propio fuera de repos, firma siempre con la misma clave para poder actualizar, permisos mínimos, datos privados nunca dentro del APK ni en GitHub.
- Estado 2026-12-13: primera APK companion (cola + biblioteca con buscador) creada y firmada v2/v3, verificada con apksigner/aapt2 (M-84); falta solo instalarla en el celular y probarla en uso real.

## Posibilidades con GemBridge

GemBridge (obra de mingzi206-gh, licencia MIT) es el puente principal; `gembridge-companion-go` (Lucas Mateo Tabares Franco, MIT) es el companion de cola/misiones. No son lo mismo y se complementan:

| Pieza | Qué da |
|---|---|
| GemBridge principal local (`uvx --refresh gembridge up`) | Archivos, terminal y herramientas del PC; interfaz local y MCP Hub |
| Companion Go registrado en el MCP Hub | 47 herramientas `workflow_*`: cola, misiones, leases, heartbeat, verificación, resumen de cola y salud de ruta |
| Gemini Web conectado por MCP | Maneja el PC/servidor desde el navegador, sin copiar y pegar, invocando el conector con `@` en chat nuevo |
| Servidor de la casa | GemBridge v0.12.0 + companion Go v0.6.0 en producción, emparejamientos intactos |

Registro del companion en el PC: abrir la interfaz local de GemBridge → MCP Hub → Add manually → Paste JSON, apuntando al `.exe` con su `--state-dir` y `--workspace`. Verificación: el companion aparece en el Hub con sus 47 herramientas.

## Qué se puede construir encima

- **Escritorio Windows firmado:** companion desktop, biblioteca de libros offline, formuladores y calculadoras de campo, instalador casa.
- **Android de campo:** cola/misiones en el bolsillo, biblioteca, fichas técnicas, captura de visitas y sincronización al volver a señal.
- **Agentes con manos locales:** Gemini u otro cliente MCP operando archivos/terminal del PC y la cola de misiones en la misma sesión, con compuerta de verificación y permisos por perfil.
- **Productos vendibles:** cada libro/repo maduro puede salir como programa Windows/Android firmado, con Release en GitHub y actualización por versión.

## Reglas de la casa para esta vía

1. Go por defecto para programas instalables Windows/Android y servicios; Python queda para libros, datos, agronomía y paquetes PyPI.
2. Nada de credenciales, datos personales ni keystores en repos; firma y cuentas fuera del código.
3. Toda publicación con pruebas verdes, SHA256 y notas de versión; crédito y licencia MIT de GemBridge siempre visibles.
4. Cada actualización de GemBridge se porta al companion Go a la par y se verifica antes de adoptar.
5. Entrega de ejecutables por Release/enlace directo, nunca por adjunto de correo.

## Privacidad

Este documento no contiene correos, claves, tokens ni datos de terceros. La cuenta de desarrollador y las claves de firma se gestionan fuera de los repositorios.
