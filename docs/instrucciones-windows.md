gembridge-companion-go v0.6.0 para Windows (64 bits)
Autor: Lucas Mateo Tabares Franco. Licencia MIT.
GemBridge (el puente principal) es obra de mingzi206-gh, licencia MIT.

QUÉ ES ESTE BINARIO, SIN VUELTAS
- Es TU companion en Go: 47 herramientas MCP workflow_* (cola de misiones,
  lease/heartbeat, bloqueos, evidencia SHA-256, verificador distinto del
  productor, resumen de cola y salud de ruta).
- NO es el puente principal: por sí solo NO le da a Gemini control general
  de archivos ni de la terminal de tu PC. Eso lo hace GemBridge principal
  instalado localmente. El companion se conecta a ese puente como MCP local
  y le suma tus mejoras de cola/verificación.
- En el servidor ya está en producción sirviendo a Gemini (v0.6.0). Este
  .exe es para tenerlo también en tu computador de la casa.

INSTALACIÓN EN TU PC (5 minutos)
1. Descarga el ZIP del Release en GitHub y descomprímelo en:
   C:\gembridge-companion-go
   Deben quedar ahí: gembridge-companion-go.exe, este archivo y LICENSE.
2. Abre PowerShell (tecla Windows, escribe PowerShell, Enter) y pega:
   cd C:\gembridge-companion-go
   .\gembridge-companion-go.exe version
   Debe responder: gembridge-companion-go 0.6.0
3. Prueba rápida sin tocar nada tuyo:
   .\gembridge-companion-go.exe demo
   Debe mostrar la misión M-demo terminada, con productor y verificador
   distintos y 47 herramientas.
4. Si Windows SmartScreen dice "Windows protegió tu PC": es porque el
   binario no lleva firma comercial. Pulsa "Más información" y luego
   "Ejecutar de todas formas". Verifica antes el SHA-256 del .exe con:
   Get-FileHash .\gembridge-companion-go.exe -Algorithm SHA256
   y compáralo con el hash de SHA256.txt dentro del ZIP (y el .sha256 del Release).

PARA QUE GEMINI MANEJE TU PC CON TUS MEJORAS
1. Instala el puente principal local (una sola vez), en PowerShell:
   uvx --refresh gembridge up
   Sigue el emparejamiento que muestre en pantalla. Ese puente es el que
   da acceso a archivos y terminal de tu PC; tú decides qué carpetas
   compartes. No compartas carpetas con claves ni documentos sensibles.
2. Registra tu companion Go como MCP local dentro de GemBridge, apuntando a:
   C:\gembridge-companion-go\gembridge-companion-go.exe
   con argumentos:
   --state-dir C:\gembridge-companion-go\estado --workspace C:\gembridge-companion-go
   Así Gemini ve, además del control del PC, tus 47 herramientas workflow_*.
3. Deja el puente corriendo mientras quieras que Gemini trabaje en tu PC.
   Al cerrarlo, Gemini pierde el acceso a ese computador.

COMANDOS ÚTILES DEL COMPANION
   .\gembridge-companion-go.exe version
   .\gembridge-companion-go.exe demo
   .\gembridge-companion-go.exe queue-brief --markdown
   .\gembridge-companion-go.exe route-check

SEGURIDAD
- El companion no contiene credenciales ni se conecta solo a producción.
- El estado local queda en la carpeta que indiques con --state-dir.
- Nunca pegues claves ni tokens en chats ni en archivos del workspace
  compartido con Gemini.

REGISTRO EXACTO EN EL MCP HUB (paso a paso)
1. Con el puente principal corriendo, abre http://127.0.0.1:8787/ui
2. MCP Hub -> + Add manually -> Paste JSON / JSONC
3. Pega este bloque y guarda:

{
  "mcpServers": {
    "gembridge-companion-go": {
      "command": "C:\\gembridge-companion-go\\gembridge-companion-go.exe",
      "args": [
        "--state-dir", "C:\\gembridge-companion-go\\estado",
        "--workspace", "C:\\gembridge-companion-go"
      ]
    }
  }
}

4. En Gemini Web abre un chat NUEVO e invoca el conector con @.
   En chats viejos Gemini no adjunta el conector solo.
5. Si lee pero no escribe: en /ui revisa perfil Standard o Power
   (no Read-Only) y Pause writes en OFF.
Verificación: en MCP Hub el companion aparece con sus 47
herramientas workflow_*.
