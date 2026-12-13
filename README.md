<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-experimental-orange?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>Español</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Perfil de Lucas Mateo Tabares Franco</a></p>

# gembridge-companion-go

Companion experimental en **Go** para GemBridge, de **Lucas Mateo Tabares Franco**.
Es un proyecto de prueba, independiente y público: explora si el companion que hoy
vive en Python (`iglm/gembridge-companion`) gana en binario único, arranque,
memoria y concurrencia al escribirse en Go.

**Frontera dura:** este repositorio no toca producción. No se conecta al
GemBridge en servicio, no usa sus emparejamientos, no lee su cola real y no
contiene credenciales ni datos privados. Todo el código y los ejemplos son
sintéticos.

## Arquitectura en una mirada

```mermaid
flowchart LR
    A[Cliente IA] --> B[GemBridge MCP]
    B --> C[Companion Go - experimental]
    C --> D[Cola de misiones<br/>lease + heartbeat]
    C --> E[Bloqueos codificados B-*]
    C --> F[Evidencia SHA-256]
    C --> G[Verificador distinto<br/>del productor]
    C --> H[Cuotas fail-closed]
```

## Qué incluye hoy (v0.1.0)

| Paquete | Qué resuelve |
|---|---|
| `internal/companion` | Cola de misiones S/M/L con estados, lease, heartbeat, bloqueos `B-*`, evidencia obligatoria y verificador distinto del productor |
| `internal/evidence` | Recibos SHA-256 de evidencia, en memoria o por archivo en streaming |
| `internal/quota` | Presupuesto de cuota fail-closed: si no alcanza, el trabajo no arranca |
| `cmd/gembridge-companion-go` | CLI de prueba con `version` y `demo` sintético de punta a punta |

Solo biblioteca estándar de Go: cero dependencias externas.

## Uso

```bash
go test ./...
go run ./cmd/gembridge-companion-go version
go run ./cmd/gembridge-companion-go demo
```

La demo crea una misión sintética, la reclama un productor, adjunta evidencia
con hash y la cierra un verificador distinto. Salida esperada (JSON): misión
`M-demo`, estado `terminada`, productor y verificador diferentes y recibo
SHA-256 de la evidencia.

## Verificación

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[CI verde en GitHub Actions]
```

Las pruebas cubren: ciclo de vida completo, productor que no puede
verificarse a sí mismo, lease ocupado y heartbeat, bloqueo sin código
rechazado, orden S → M → L, recibos de evidencia y cuota fail-closed.

## Paridad con el companion Python

La meta declarada es llegar a todo lo del companion Python, por piezas y
medido. La matriz viva de paridad y el orden de migración están en
[docs/paridad-companion.md](docs/paridad-companion.md). Nada se declara
migrado sin prueba que lo demuestre.

## English summary

Experimental Go companion for GemBridge by Lucas Mateo Tabares Franco.
Standard library only: an S/M/L mission queue with leases, heartbeats, coded
blockers, mandatory evidence, a verifier that must differ from the producer,
SHA-256 evidence receipts and a fail-closed quota budget. Test project only:
it never touches the production GemBridge service, its pairings or its real
queue, and contains no credentials or private data.

## Licencia

MIT. Autor: Lucas Mateo Tabares Franco.
