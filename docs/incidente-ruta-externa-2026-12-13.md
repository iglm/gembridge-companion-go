# Incidente de ruta externa GemBridge — 2026-12-13

## Qué pasó

Desde las 07:04 America/Bogota, las peticiones desde la salida de las
cuentas Muse hacia `https://gembridge.lucasmateo.cloud/mcp` colgaban
unos 10 segundos y terminaban en respuesta vacía. Muse 6 no pudo
confirmar si su reclamo quedó registrado (sí quedó: misión en curso a
su nombre, lease vigente) e hizo bien en no re-reclamar a ciegas.

## Evidencia (verificada el mismo día)

- En el servidor, GemBridge y Traefik responden al instante por
  127.0.0.1 y por la IP pública local: `/mcp` 401 en ~0,014 s,
  web principal 200 en ~0,025 s. Sin errores de interfaz, conntrack
  315/262144, firewall sin bloqueo web, fail2ban solo SSH.
- Nodos independientes en 5 países (Brasil, Hungría, Irán, Turquía,
  EE. UU.) recibieron 401 en 0,09–0,60 s; la web principal, 200 en
  3 países. La ruta pública del servidor está sana.
- Captura de paquetes en el servidor durante un intento fallido:
  cero paquetes del rango de salida afectado. El intento nunca
  llegó al servidor; el corte está en la ruta de salida de las
  cuentas Muse hacia la IP del servidor, no en GemBridge.
- El fallo es intermitente: 1 de 12 intentos externos respondió.

## Regla que queda

1. Respuesta vacía o timeout no significa servicio colgado: primero
   clasificar ruta contra servicio (este documento + `route-check`).
2. Nunca reiniciar GemBridge a ciegas por un corte de ruta.
3. Nunca re-reclamar a ciegas: verificar el estado del reclamo por
   una vía independiente (cola en el servidor) o en la primera
   lectura que responda.
4. Reintentar lecturas con espera creciente y jitter
   (`gembridge-companion-go route-check`), sin martillar: varios
   trabajadores reintentando en bloque pueden empeorar el filtrado.

## Comando

```bash
gembridge-companion-go route-check            # 4 intentos, backoff 2s/4s/8s + jitter
gembridge-companion-go route-check -attempts 6 https://gembridge.lucasmateo.cloud/mcp
```

Salida JSON con clase por intento (`ok`, `empty_reply`, `timeout`,
`dns`, `tls`, `unreachable`) y guía. Código de salida 0 si llega
cualquier respuesta HTTP (401 cuenta), 2 si la ruta sigue muda.
Sin credenciales, sin reclamos.
