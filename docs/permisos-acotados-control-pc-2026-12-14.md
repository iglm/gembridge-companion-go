# Permisos acotados para control de PC — cosecha MuseLink (2026-12-14)

Crédito de ideas: Aenvo/MuseLink (MIT), rody8708/zendrhax-link (Apache-2.0) y darek225/muse-pc-app (MIT). Texto y diseño propios de Lucas Mateo Tabares Franco; sin código de terceros.

Reglas para cualquier control de PC que se conecte al companion:
1. Token independiente por Muse, guardado solo como hash; rotar/revocar uno no afecta a los demás.
2. Alcance por carpetas explícitas; nunca disco completo por defecto; rutas de credenciales siempre excluidas.
3. Comandos apagados por defecto; al encenderlos, sandbox de escritura restringida y fallo cerrado si el sandbox no está disponible.
4. Permisos en tres niveles por acción: bloquear, preguntar siempre, permitir. Los perfiles solo los cambia el dueño.
5. Aprobación fuera de banda con PIN independiente: el agente nunca se autoaprueba ni amplía carpetas.
6. Red: Tailscale Serve dentro de la tailnet; Funnel público solo con decisión expresa y PIN. Nada de relays de terceros.
7. Respaldo de cada archivo antes de editarlo, con deshacer; registro de auditoría con tokens redactados; pausa total que cancela trabajos en curso.
8. Primera prueba siempre en carpeta desechable con archivo no sensible antes de ampliar alcance.
