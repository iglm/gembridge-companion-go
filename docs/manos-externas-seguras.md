# Manos externas seguras (v0.10.0)

[English](manos-externas-seguras.en.md)

Nueva herramienta MCP de solo lectura `workflow_external_hands` (49 herramientas en total). Es la mano externa de GemBridge para trabajo que exige servidor, workspace o red; el cálculo puro sigue en el agente local a 0 tokens.

Acciones:

- `capabilities`: límites duros declarados.
- `inspect_file`: inspección segura dentro del workspace o raíz de lectura autorizada; hash SHA-256 hasta 8 MiB, symlinks que escapan se rechazan, directorios listan hasta 100 entradas.
- `network_diagnose`: DNS + estado HTTP de una URL pública, sin devolver el cuerpo.
- `web_read`: lectura acotada de página pública (512 KiB, 8.000 runas de texto), título y texto plano.

Seguridad: anti-SSRF en URL inicial, resolución DNS y cada redirección (máx. 5); sin shell, sin cookies, sin credenciales en URL, sin escrituras y sin tocar OAuth ni emparejamientos. Los muros de login no se saltan; no hay JavaScript.

Autor: Lucas Mateo Tabares Franco. Licencia MIT.
