# Safe external hands (v0.10.0)

[Español](manos-externas-seguras.md)

New read-only MCP tool `workflow_external_hands` (49 tools total). It is GemBridge's external hand for work that needs the server, workspace or network; pure calculation stays in the local agent at 0 tokens.

Actions:

- `capabilities`: declared hard limits.
- `inspect_file`: safe inspection inside the workspace or an authorized read root; SHA-256 up to 8 MiB, escaping symlinks rejected, directories list up to 100 entries.
- `network_diagnose`: DNS + HTTP status for a public URL, without returning the body.
- `web_read`: bounded public page reading (512 KiB, 8,000 text runes), title and plain text.

Security: anti-SSRF on the initial URL, DNS resolution and every redirect (max 5); no shell, cookies, URL credentials or writes, and OAuth/pairings are never touched. Login walls are not bypassed; there is no JavaScript.

Author: Lucas Mateo Tabares Franco. MIT license.
