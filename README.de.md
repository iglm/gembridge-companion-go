<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>Deutsch</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Profil von Lucas Mateo Tabares Franco</a></p>

# gembridge-companion-go

Companion in **Go** für GemBridge, von **Lucas Mateo Tabares Franco**. Unabhängiges, öffentliches Projekt mit **vollständiger Parität** gegenüber dem Python-Companion (`iglm/gembridge-companion` v0.5.1): **51 MCP-Werkzeuge `workflow_*`**, Missionswarteschlange mit Belegtor, Zero-Wait-Delegation, Quoten, Kontext, Checkpoints und Ops, in einem einzigen Binary und nur Standardbibliothek. Er wird parallel zum Originalzweig von GemBridge (Werk von **mingzi206-gh**, MIT-Lizenz) und zum Python-Companion aktualisiert.

**Harte Grenze:** Der Code dieses Repositorys verbindet sich nicht von selbst mit Produktion und enthält keine Zugangsdaten oder privaten Daten; ihn zu deployen ist Entscheidung des Operators mit umkehrbarem Backup. Er führt auch keine Befehle aus und steuert weder Konsole noch Desktop noch Handy (`allow_shell: false`): Er validiert Einträge und Dateien, und die echte Ausführung geschieht auf der Maschine oder dem Gerät des Produzenten. Der gesamte Code und die Beispiele sind synthetisch.

## Architektur auf einen Blick

```mermaid
flowchart LR
    A[KI-Client] --> B[GemBridge MCP]
    B --> C[Go-Companion - experimentell]
    C --> D[Missionswarteschlange<br/>Lease + Heartbeat]
    C --> E[Kodierte Blockaden B-*]
    C --> F[SHA-256-Belege]
    C --> G[Verifizierer verschieden<br/>vom Produzenten]
    C --> H[Fail-closed-Quoten]
```

## Was heute enthalten ist (v0.12.0, kompatibel mit GemBridge v0.12.2)

v0.12.0 (2026-12-16): Super-Paritäts-Update mit Chase — `workflow_chase_parity` plant und verifiziert nur lesend: Swarm und Subagenten mit Rollen, personenartige kleine Warteschlange, lokales Modell nach RAM ohne Ollama, Hilfsmodell-Karte, Chainlog/Merkle-Verifikation, monatliches LLM-Panel und sichtbare Gedanken mit redigierten Geheimnissen. Detail: [docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md).

v0.10.0 (2026-12-15): sichere, nur lesende externe Hand `workflow_external_hands` — Inspektion von Workspace-Dateien, Netzwerkdiagnose und begrenztes Web-Lesen, Anti-SSRF, ohne Shell/Cookies/Zugangsdaten und ohne OAuth/Kopplungen zu berühren. Detail: [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md). v0.9.1 (2026-12-13): Die 48 Werkzeuge deklarieren die vier MCP-Annotationen (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) als explizite Booleans gemäß ihrem echten Verhalten, Anforderung von MCP-Verzeichnissen wie M8ven; bereit für das nächste Deployment, Produktion bleibt auf v0.9.0 bis zum verifizierten Redeploy. v0.9.0 (2026-12-13, siehe [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md)): automatische Rotation von `queue.json.bak-*`-Backups nach jedem Speichern —20 jüngste + 1 täglich für 14 Tage + 1 wöchentlich für 8 Wochen; der Überschuss wird komprimiert mit SHA-256-Manifest archiviert, verifiziert vor dem Entfernen der Originale; lebende Warteschlange und Wiederherstellungskopie unantastbar; per Umgebung konfigurierbar— plus CLI `retention backups` (Dry-Run standardmäßig) und `retention budget` (Byte-Budget je Verzeichnis, Exit 2 bei Überschreitung) für geräuschlose wöchentliche Prüfung. In Produktion gemessen: 428 Backups, 346.916.047 angesammelte Bytes ohne Ausdünnung.

v0.8.0 (2026-12-13, siehe [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md)): sichere Aufbewahrung und Aufräumung per CLI (`retention plan|archive|artifacts`, Dry-Run standardmäßig) —abgeschlossene Missionen werden nach 90 Tagen oder bei Überschreiten von 200 aus der lebenden Warteschlange archiviert, mit kompaktem Index und per SHA-256 verifiziertem Archiv; blockierte/laufende werden nie berührt— und Inventar von APK/MSIX/ZIP/EXE-Artefakten nach Hash/Größe/Alter, wo nur exakte Duplikate oder verifizierte archivierte Kopien gelöscht werden, mit Manifest; überholte Versionen werden nur berichtet und die einzige Kopie ist unantastbar.

v0.7.0 (2026-12-13, siehe [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md)): Tor verifizierbarer Belege —per SHA-256 gebundener Bericht und Eintrag ausgeführten Tests (`test_evidence`, Log neu gehasht) zum Einreichen und zum Abschließen; Legacy-Mission geht nicht mehr per Erklärung durch; Verifizierer verschieden von Produzent, Lease-Inhaber und Einreicher; Ausnahmen je Befund—, Kontext-Hygiene (begrenzte/kompakte Liste mit erklärter Auslassung, gedeckelte Historie und Log, duplikatfreier Start) und Paket-Preflight für Xbox/Windows/Android (`workflow_package_preflight` und CLI `package-check`), das trennt, was der Server validiert, vom Beweis auf dem Endgerät mit Belegen. Produktion bleibt auf v0.6.0 bis zum verifizierten Redeploy.

v0.6.0 (2026-12-13, siehe [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md)): verifizierte Kompatibilität mit GemBridge v0.12.0 von mingzi206-gh (MIT) und Companion-Prozess in Produktion anstelle des Python, mit derselben Warteschlange und ohne Clients neu zu koppeln.

## Davor (v0.5.0, Warteschlangen-Zusammenfassung in einem Aufruf)

v0.5.0 (2026-12-13, siehe [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md)): `workflow_queue_brief` fasst die Warteschlange in einem einzigen Aufruf für Clients wie Gemini zusammen —exakte Zählungen, kompakte Einträge mit erklärter Auslassung unter hartem Byte-Budget, abgelaufene Leases, fertiges Markdown und genau eine menschliche Entscheidung je Zug— mit optionaler integrierter Routengesundheit und CLI `queue-brief`. Nur lesend: beansprucht nie und sendet keine Zugangsdaten.

## Davor (v0.4.0, vollständige Parität + verkabeltes Ökosystem + Resilienz)

v0.4.0 (Plan genehmigt 2026-12-13, siehe [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md)): Die 5 Ökosystem-Politiken laufen bereits über die echte Warteschlange (`workflow_ops_observe` und CLI `ecosystem-eval`, nur lesend ohne `--apply`), automatische Wiederherstellung abgelaufener Leases mit 5 Min. Gnade und Versuchen mit Ereignis (beim dritten Abprall Blockade `B-SIN-ACTIVIDAD`), und persistentes Anti-Rauschen zwischen Neustarts. Einziger Companion des Hauses: Der Python wurde am 2026-12-13 mit vorherigem Backup gelöscht.

v0.3.1 (Tiefenanalyse 2026-12-13, siehe [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md)): idempotentes Beanspruchen mit `operation_id` (Wiederholen nach verlorener Antwort beansprucht keine zweite Mission), dauerhaftes Speichern mit fsync + `.bak`-Backup und Korruptions-Wiederherstellung, Lock mit Eigentümer und Waisen-Wiederherstellung, und `route-check`, das gesunde Route von Dienst in 5xx unterscheidet.

| Paket | Was es löst |
|---|---|
| `internal/server` | MCP-JSON-RPC-2.0-Server über stdio: 51 Werkzeuge `workflow_*`, Modi read/write/mixed, Belegtor, Delegation |
| `internal/missionqueue` | Batch-Warteschlange mit Zustandsmaschine, JSON-Schema-v2-Persistenz, Revision, portablem Lock, verknüpfter Wiedereröffnung |
| `internal/companion` | S/M/L-Warteschlange mit Lease, Heartbeat, `B-*`-Blockaden und Verifizierer verschieden vom Produzenten |
| `internal/contexttools` | Kontext-Selektor, CSV-Profil, Diff/Rollback-Checkpoints, Sitzungs-Resume + CLI |
| `internal/delegatetools` | Zero-Wait-Delegation: Prepare, kompakter Status, Report mit Byte-Deckel |
| `internal/batchtools` | Claims Validate, Evidence Pack, Prompt Render mit lebenden Namen |
| `internal/qualitytools` / `internal/inspectortools` | Privacy Guard, CSV-Schema, Claims-Audit, Links, DOI, Dezimalen |
| `internal/quotatools` / `internal/p1tools` | Profile je Phase, Invoice, Delta Read, Wiederherstellungs-Index, Quoten-Kalender |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog Dry-Run, Fail-closed-Readiness, hash-verkettete Lieferbelege |
| `internal/templates` / `internal/blockerinbox` | 13 generische Vorlagen und Blockaden-Inbox |
| `internal/notas` | Verknüpfte Markdown-Notizen: eindeutige ID, `[[id]]`, Vorlagen je Typ, Etiketten, gebrochene/verwaiste Links, Backlinks und generierter Index (zk-Ideen, eigener MIT-Code) |
| `internal/features` / `internal/evidence` / `internal/quota` | Anhänge, Kriterien, Abhängigkeiten, SHA-256-Belege, Fail-closed-Quote |
| `internal/ecosystem` | Ökosystem-Verbesserungen v0.3.0: ehrliche Zündung, Neuzuweisung von Verifikationen, S/M/L-Eindämmung eine Entscheidung, Anti-Rauschen Stille ohne Neuigkeit, leichtes Start-Gedächtnis ([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | Warteschlangen-Zusammenfassung in einem Aufruf: exakte Zählungen, erklärte Auslassung, Byte-Budget, einzige Entscheidung |
| `internal/packagecheck` | Paket-Preflight für Xbox/Windows/Android: Identität, wachsende Version, Artefakt und Assets nach Hash; Beweis auf dem Gerät getrennt mit Belegen |
| `internal/routehealth` | Prüfung öffentlicher Route mit Wiederholungen, Backoff mit Jitter und Fehlerklassifikation; leere Antwort ist kein hängender Dienst ([Vorfall 2026-12-13](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | Einziges Binary: MCP-Server (Standard), synthetische `version`, `demo` und `ecosystem`, `context`-CLI, `route-check` öffentlicher Route mit Wiederholungen und Backoff |

Nur Go-Standardbibliothek: null externe Abhängigkeiten.

## Nutzung

```bash
go test ./...
go run ./cmd/gembridge-companion-go version
go run ./cmd/gembridge-companion-go demo
go run ./cmd/gembridge-companion-go ecosystem  # 5 políticas de ecosistema, datos sintéticos
go run ./cmd/gembridge-companion-go queue-brief --markdown  # parte de cola en una hoja
go run ./cmd/gembridge-companion-go route-check  # ruta pública GemBridge: reintentos con backoff, sin credenciales ni reclamos
go run ./cmd/gembridge-companion-go package-check metadata.json  # preflight Xbox/Windows/Android: metadatos en servidor, prueba en dispositivo aparte
# Servidor MCP stdio (mismos flags/env que el companion Python):
go run ./cmd/gembridge-companion-go --state-dir ~/.gembridge-companion --workspace .
```

Die Demo erstellt eine synthetische Mission, ein Produzent beansprucht sie, hängt gehashte Belege an und ein anderer Verifizierer schließt sie. Erwartete Ausgabe (JSON): Mission `M-demo`, Zustand `terminada`, verschiedene Produzenten und Verifizierer und SHA-256-Beleg der Evidenz.

## Verifikation

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[CI grün auf GitHub Actions]
```

Die Tests decken ab: vollständigen Lebenszyklus, Produzent, der sich nicht selbst verifizieren kann, besetztes Lease und Heartbeat, Blockade ohne Code abgelehnt, Reihenfolge S → M → L, Beleg-Quittungen und Fail-closed-Quote.

## Parität mit dem Python-Companion

Vollständige Parität in v0.2.0 erreicht und durch Tests in jedem Paket verifiziert. Die lebende Matrix steht in [docs/paridad-companion.md](docs/paridad-companion.md) und die Dokumentation des Python-Companions lebt in `docs/companion-python/`. Jede neue Version von GemBridge oder des Python-Companions wird geprüft und parallel portiert.

## Englische Zusammenfassung

Go-Companion für GemBridge von Lucas Mateo Tabares Franco, in vollständiger Parität mit dem Python-Companion: 50 MCP-Workflow-Werkzeuge über stdio JSON-RPC 2.0, Missionswarteschlange mit Tor verifizierbarer Belege (hash-gebundener Bericht plus Eintrag ausgeführten Tests, anderer Verifizierer), Paket-Preflight für Xbox/Windows/Android, das Server-Metadatenprüfungen vom Beweis auf dem Gerät trennt, Zero-Wait-Delegation, Quotenbuchhaltung, Kontext-Werkzeuge und Ops-Muster. Nur Standardbibliothek, einziges Binary. GemBridge selbst ist von mingzi206-gh (MIT); dieser Companion folgt dem Originalzweig und berührt Produktion nie ohne ausdrückliche Befehle.

## Lizenz

MIT. Autor: Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh (MIT).
