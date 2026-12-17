<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>Français</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Profil de Lucas Mateo Tabares Franco</a></p>

# gembridge-companion-go

Companion en **Go** pour GemBridge, de **Lucas Mateo Tabares Franco**. Projet indépendant et public à **parité complète** avec le companion Python (`iglm/gembridge-companion` v0.5.1) : **51 outils MCP `workflow_*`**, file de missions avec porte de preuves, délégation zero-wait, quotas, contexte, checkpoints et ops, dans un binaire unique et bibliothèque standard seulement. Il est mis à jour en parallèle avec la branche originale de GemBridge (œuvre de **mingzi206-gh**, licence MIT) et avec le companion Python.

**Frontière dure :** le code de ce dépôt ne se connecte pas tout seul à la production et ne contient ni identifiants ni données privées ; le déployer est la décision de l'opérateur avec une sauvegarde réversible. Il n'exécute pas non plus de commandes et ne contrôle ni console, ni bureau, ni téléphone (`allow_shell: false`) : il valide des enregistrements et des fichiers, et l'exécution réelle a lieu sur la machine ou l'appareil du producteur. Tout le code et les exemples sont synthétiques.

## Architecture en un coup d'œil

```mermaid
flowchart LR
    A[Client IA] --> B[GemBridge MCP]
    B --> C[Companion Go - expérimental]
    C --> D[File de missions<br/>lease + heartbeat]
    C --> E[Blocages codés B-*]
    C --> F[Preuves SHA-256]
    C --> G[Vérificateur distinct<br/>du producteur]
    C --> H[Quotas fail-closed]
```

## Ce qui est inclus aujourd'hui (v0.12.0, compatible avec GemBridge v0.12.2)

v0.12.0 (2026-12-16) : super mise à jour de parité avec Chase — `workflow_chase_parity` planifie et vérifie en lecture seule : swarm et sous-agents avec rôles, petite file façon personne, modèle local selon la RAM sans Ollama, carte des auxiliaires, vérification chainlog/Merkle, panneau LLM mensuel et pensées visibles avec secrets expurgés. Détail : [docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md).

v0.10.0 (2026-12-15) : main externe sûre en lecture seule `workflow_external_hands` — inspection de fichiers du workspace, diagnostic réseau et lecture web bornée, anti-SSRF, sans shell/cookies/identifiants et sans toucher OAuth/appairages. Détail : [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md). v0.9.1 (2026-12-13) : les 48 outils déclarent les quatre annotations MCP (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) comme booléens explicites selon leur comportement réel, exigence des annuaires MCP comme M8ven ; prêt pour le prochain déploiement, la production reste en v0.9.0 jusqu'à un redéploiement vérifié. v0.9.0 (2026-12-13, voir [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md)) : rotation automatique des sauvegardes `queue.json.bak-*` après chaque enregistrement —20 récentes + 1 quotidienne pendant 14 jours + 1 hebdomadaire pendant 8 semaines ; l'excès est archivé compressé avec un manifeste SHA-256 vérifié avant de retirer les originaux ; file vive et copie de récupération intouchables ; configurable par environnement— plus CLI `retention backups` (dry-run par défaut) et `retention budget` (budget d'octets par dossier, sortie 2 si dépassé) pour un contrôle hebdomadaire sans bruit. Mesuré en production : 428 sauvegardes, 346.916.047 octets accumulés sans élagage.

v0.8.0 (2026-12-13, voir [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md)) : rétention et nettoyage sûrs par CLI (`retention plan|archive|artifacts`, dry-run par défaut) —les missions terminées sont archivées hors de la file vive après 90 jours ou au-delà de 200, avec index compact et archive vérifiée par SHA-256 ; bloquées/en cours jamais touchées— et inventaire d'artefacts APK/MSIX/ZIP/EXE par hash/taille/âge où seuls les doublons exacts ou les copies archivées vérifiées sont supprimés, avec manifeste ; les versions dépassées sont seulement rapportées et la copie unique est intouchable.

v0.7.0 (2026-12-13, voir [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md)) : porte de preuves vérifiables —rapport lié par SHA-256 et enregistrement de test exécuté (`test_evidence`, journal re-haché) pour soumettre et pour terminer ; une mission legacy ne passe plus sur déclaration ; vérificateur distinct du producteur, du détenteur du lease et du soumettant ; exemptions par constat—, hygiène de contexte (liste bornée/compacte avec omission déclarée, historique et journal plafonnés, démarrage sans doublons) et préflight de paquets Xbox/Windows/Android (`workflow_package_preflight` et CLI `package-check`) qui sépare ce que le serveur valide de la preuve sur l'appareil final avec preuves. La production reste en v0.6.0 jusqu'à un redéploiement vérifié.

v0.6.0 (2026-12-13, voir [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md)) : compatibilité vérifiée avec GemBridge v0.12.0 de mingzi206-gh (MIT) et processus companion en production à la place du Python, avec la même file et sans ré-appairer les clients.

## Avant (v0.5.0, résumé de file en un appel)

v0.5.0 (2026-12-13, voir [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md)) : `workflow_queue_brief` résume la file en un seul appel pour des clients comme Gemini —comptes exacts, entrées compactes avec omission déclarée sous un budget d'octets dur, leases expirés, Markdown prêt et exactement une décision humaine par tour— avec santé de route optionnelle intégrée et CLI `queue-brief`. Lecture seule : il ne revendique ni n'envoie jamais d'identifiants.

## Avant (v0.4.0, parité complète + écosystème câblé + résilience)

v0.4.0 (plan approuvé le 2026-12-13, voir [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md)) : les 5 politiques d'écosystème tournent déjà sur la vraie file (`workflow_ops_observe` et CLI `ecosystem-eval`, lecture seule sans `--apply`), récupération automatique des leases expirés avec 5 min de grâce et tentatives avec événement (au troisième rebond, blocage `B-SIN-ACTIVIDAD`), et anti-bruit persistant entre redémarrages. Companion unique de la maison : le Python a été supprimé le 2026-12-13 avec sauvegarde préalable.

v0.3.1 (analyse profonde 2026-12-13, voir [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md)) : revendication idempotente avec `operation_id` (réessayer après une réponse perdue ne revendique pas une deuxième mission), enregistrement durable avec fsync + sauvegarde `.bak` et récupération en cas de corruption, verrou avec propriétaire et récupération d'orphelins, et `route-check` qui distingue une route saine d'un service en 5xx.

| Paquet | Ce qu'il résout |
|---|---|
| `internal/server` | Serveur MCP JSON-RPC 2.0 par stdio : 51 outils `workflow_*`, modes read/write/mixed, porte de preuves, délégation |
| `internal/missionqueue` | File de lots avec machine à états, persistance JSON schema v2, révision, verrou portable, réouverture liée |
| `internal/companion` | File S/M/L avec lease, heartbeat, blocages `B-*` et vérificateur distinct du producteur |
| `internal/contexttools` | Sélecteur de contexte, profil CSV, checkpoints diff/rollback, reprise de session + CLI |
| `internal/delegatetools` | Délégation zero-wait : prepare, status compact, report avec plafond d'octets |
| `internal/batchtools` | Claims validate, evidence pack, prompt render avec noms vivants |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard, schéma CSV, audit de claims, liens, DOI, décimales |
| `internal/quotatools` / `internal/p1tools` | Profils par phase, invoice, delta read, index de récupération, calendrier de quotas |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run, readiness fail-closed, reçus de livraison chaînés par hash |
| `internal/templates` / `internal/blockerinbox` | 13 modèles génériques et boîte de blocages |
| `internal/notas` | Notes Markdown liées : ID unique, `[[id]]`, modèles par type, étiquettes, liens cassés/orphelines, backlinks et index généré (idées de zk, code propre MIT) |
| `internal/features` / `internal/evidence` / `internal/quota` | Pièces jointes, critères, dépendances, reçus SHA-256, quota fail-closed |
| `internal/ecosystem` | Améliorations d'écosystème v0.3.0 : ignition honnête, réassignation de vérifications, confinement S/M/L une décision, anti-bruit silence sans nouveauté, mémoire légère de démarrage ([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | Résumé de file en un appel : comptes exacts, omission déclarée, budget d'octets, décision unique |
| `internal/packagecheck` | Préflight de paquets Xbox/Windows/Android : identité, version croissante, artefact et assets par hash ; preuve sur l'appareil séparée avec preuves |
| `internal/routehealth` | Contrôle de route publique avec réessais, backoff avec jitter et classification d'échecs ; une réponse vide n'est pas un service bloqué ([incident 2026-12-13](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | Binaire unique : serveur MCP (défaut), `version`, `demo` et `ecosystem` synthétiques, CLI `context`, `route-check` de route publique avec réessais et backoff |

Bibliothèque standard de Go seulement : zéro dépendance externe.

## Usage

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

La démo crée une mission synthétique, un producteur la revendique, joint des preuves hachées et un vérificateur distinct la clôt. Sortie attendue (JSON) : mission `M-demo`, état `terminada`, producteur et vérificateur différents et reçu SHA-256 des preuves.

## Vérification

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[CI verte sur GitHub Actions]
```

Les tests couvrent : cycle de vie complet, producteur qui ne peut pas se vérifier lui-même, lease occupé et heartbeat, blocage sans code rejeté, ordre S → M → L, reçus de preuves et quota fail-closed.

## Parité avec le companion Python

Parité complète atteinte en v0.2.0 et vérifiée par des tests dans chaque paquet. La matrice vivante est dans [docs/paridad-companion.md](docs/paridad-companion.md) et la documentation du companion Python vit dans `docs/companion-python/`. Chaque nouvelle version de GemBridge ou du companion Python est révisée et portée en parallèle.

## Résumé en anglais

Companion en Go pour GemBridge de Lucas Mateo Tabares Franco, à parité complète avec le companion Python : 50 outils MCP de workflow par stdio JSON-RPC 2.0, file de missions avec porte de preuves vérifiables (rapport lié par hash plus enregistrement de test exécuté, vérificateur distinct), préflight de paquets Xbox/Windows/Android séparant les contrôles de métadonnées du serveur de la preuve sur l'appareil, délégation zero-wait, comptabilité de quotas, outils de contexte et motifs d'ops. Bibliothèque standard seulement, binaire unique. GemBridge lui-même est de mingzi206-gh (MIT) ; ce companion suit la branche originale et ne touche jamais la production sans ordres explicites.

## Licence

MIT. Auteur : Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh (MIT).
