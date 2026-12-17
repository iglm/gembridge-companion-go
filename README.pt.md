<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>Português</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Perfil de Lucas Mateo Tabares Franco</a></p>

# gembridge-companion-go

Companion em **Go** para o GemBridge, de **Lucas Mateo Tabares Franco**. Projeto independente e público com **paridade completa** frente ao companion Python (`iglm/gembridge-companion` v0.5.1): **51 ferramentas MCP `workflow_*`**, fila de missões com comporta de evidência, delegação zero-wait, cotas, contexto, checkpoints e ops, num binário único e só biblioteca padrão. Atualiza-se em paralelo com o ramo original do GemBridge (obra de **mingzi206-gh**, licença MIT) e com o companion Python.

**Fronteira dura:** o código deste repositório não se conecta sozinho à produção nem contém credenciais ou dados privados; implantá-lo é decisão do operador com respaldo reversível. Também não executa comandos nem controla console, desktop ou celular (`allow_shell: false`): valida registros e arquivos, e a execução real ocorre na máquina ou dispositivo do produtor. Todo o código e os exemplos são sintéticos.

## Arquitetura num olhar

```mermaid
flowchart LR
    A[Cliente IA] --> B[GemBridge MCP]
    B --> C[Companion Go - experimental]
    C --> D[Fila de missões<br/>lease + heartbeat]
    C --> E[Bloqueios codificados B-*]
    C --> F[Evidência SHA-256]
    C --> G[Verificador distinto<br/>do produtor]
    C --> H[Cotas fail-closed]
```

## O que inclui hoje (v0.12.0, compatível com GemBridge v0.12.2)

v0.12.0 (2026-12-16): super atualização de paridade com Chase — `workflow_chase_parity` planeja e verifica em somente leitura: swarm e subagentes com papéis, filinha tipo pessoa, modelo local por RAM sem Ollama, mapa de auxiliares, verificação chainlog/Merkle, painel LLM mensal e pensamentos visíveis com segredos redactados. Detalhe: [docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md).

v0.10.0 (2026-12-15): mão externa segura de somente leitura `workflow_external_hands` — inspeção de arquivos do workspace, diagnóstico de rede e leitura web delimitada, anti-SSRF, sem shell/cookies/credenciais e sem tocar OAuth/emparelhamentos. Detalhe: [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md). v0.9.1 (2026-12-13): as 48 ferramentas declaram as quatro anotações MCP (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) como booleanos explícitos segundo seu comportamento real, requisito de diretórios MCP como M8ven; pronto para a próxima implantação, produção segue em v0.9.0 até reimplantação verificada. v0.9.0 (2026-12-13, ver [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md)): rotação automática de respaldos `queue.json.bak-*` após cada salvamento —20 recentes + 1 diário por 14 dias + 1 semanal por 8 semanas; o excesso se arquiva comprimido com manifesto SHA-256 verificado antes de retirar originais; fila viva e cópia de recuperação intocáveis; configurável por ambiente— mais CLI `retention backups` (dry-run por padrão) e `retention budget` (orçamento de bytes por diretório, saída 2 se superado) para checagem semanal sem ruído. Medido em produção: 428 respaldos, 346.916.047 bytes acumulados sem poda.

v0.8.0 (2026-12-13, ver [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md)): retenção e limpeza segura por CLI (`retention plan|archive|artifacts`, dry-run por padrão) —as missões completadas se arquivam fora da fila viva após 90 dias ou ao superar 200, com índice compacto e arquivo verificado por SHA-256; bloqueadas/em curso nunca se tocam— e inventário de artefatos APK/MSIX/ZIP/EXE por hash/tamanho/idade onde só se apagam duplicados exatos ou cópias arquivadas verificadas, com manifesto; versões superadas só se reportam e a única cópia é intocável.

v0.7.0 (2026-12-13, ver [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md)): comporta de evidência verificável —relatório enlazado por SHA-256 e prova executada registrada (`test_evidence`, log re-hasheado) para submeter e para completar; missão legacy já não passa declarada; verificador distinto de produtor, lease e quem submeteu; isenções por achado—, higiene de contexto (lista delimitada/compacta com omissão declarada, histórico e log com teto, arranque sem duplicados) e preflight de pacotes Xbox/Windows/Android (`workflow_package_preflight` e CLI `package-check`) que separa o que valida o servidor da prova em dispositivo final com evidência. Produção segue em v0.6.0 até reimplantação verificada.

v0.6.0 (2026-12-13, ver [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md)): compatibilidade verificada com GemBridge v0.12.0 de mingzi206-gh (MIT) e processo companion em produção em lugar do Python, com a mesma fila e sem reemparelhar clientes.

## Antes (v0.5.0, resumo de fila numa chamada)

v0.5.0 (2026-12-13, ver [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md)): `workflow_queue_brief` resume a fila numa só chamada para clientes como Gemini —contagens exatas, entradas compactas com omissão declarada sob orçamento duro de bytes, leases vencidos, Markdown pronto e exatamente uma decisão humana por turno— com saúde de rota opcional integrada e CLI `queue-brief`. Somente leitura: nunca reivindica nem envia credenciais.

## Antes (v0.4.0, paridade completa + ecossistema cabeado + resiliência)

v0.4.0 (plano aprovado 2026-12-13, ver [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md)): as 5 políticas de ecossistema já rodam sobre a fila real (`workflow_ops_observe` e CLI `ecosystem-eval`, somente leitura sem `--apply`), recuperação automática de leases vencidos com graça de 5 min e tentativas com evento (ao terceiro rebote, bloqueio `B-SIN-ACTIVIDAD`), e anti-ruído persistente entre reinícios. Companion único da casa: o Python se apagou em 2026-12-13 com respaldo prévio.

v0.3.1 (análise profunda 2026-12-13, ver [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md)): reivindicação idempotente com `operation_id` (tentar de novo após resposta perdida não reivindica uma segunda missão), salvamento durável com fsync + respaldo `.bak` e recuperação ante corrupção, lock com dono e recuperação de órfãos, e `route-check` que distingue rota sã de serviço em 5xx.

| Pacote | O que resolve |
|---|---|
| `internal/server` | Servidor MCP JSON-RPC 2.0 por stdio: 51 ferramentas `workflow_*`, modos read/write/mixed, comporta de evidência, delegação |
| `internal/missionqueue` | Fila de tandas com máquina de estados, persistência JSON schema v2, revisão, lock portável, reabertura enlazada |
| `internal/companion` | Fila S/M/L com lease, heartbeat, bloqueios `B-*` e verificador distinto do produtor |
| `internal/contexttools` | Seletor de contexto, perfil CSV, checkpoints diff/rollback, resume de sessão + CLI |
| `internal/delegatetools` | Delegação zero-wait: prepare, status compacto, report com teto de bytes |
| `internal/batchtools` | Claims validate, evidence pack, prompt render com nomes vivos |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard, esquema CSV, auditoria de claims, enlaces, DOI, decimais |
| `internal/quotatools` / `internal/p1tools` | Perfis por fase, invoice, delta read, índice de recuperação, calendário de cotas |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run, readiness fail-closed, recibos de entrega encadeados por hash |
| `internal/templates` / `internal/blockerinbox` | 13 plantillas genéricas e inbox de bloqueios |
| `internal/notas` | Notas Markdown enlazadas: ID único, `[[id]]`, plantillas por tipo, etiquetas, enlaces rotos/órfãs, backlinks e índice gerado (ideias de zk, código próprio MIT) |
| `internal/features` / `internal/evidence` / `internal/quota` | Anexos, critérios, dependências, recibos SHA-256, cota fail-closed |
| `internal/ecosystem` | Melhorias de ecossistema v0.3.0: ignição honesta, reatribuição de verificações, contenção S/M/L uma decisão, anti-ruído silêncio sem novidade, memória leve de arranque ([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | Resumo de fila numa chamada: contagens exatas, omissão declarada, orçamento de bytes, decisão única |
| `internal/packagecheck` | Preflight de pacotes Xbox/Windows/Android: identidade, versão crescente, artefato e assets por hash; prova em dispositivo separada com evidência |
| `internal/routehealth` | Checagem de rota pública com tentativas, backoff com jitter e classificação de falhas; resposta vazia não é serviço travado ([incidente 2026-12-13](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | Binário único: servidor MCP (padrão), `version`, `demo` e `ecosystem` sintéticos, `context` CLI, `route-check` de rota pública com tentativas e backoff |

Só biblioteca padrão de Go: zero dependências externas.

## Uso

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

A demo cria uma missão sintética, um produtor a reivindica, anexa evidência com hash e um verificador distinto a fecha. Saída esperada (JSON): missão `M-demo`, estado `terminada`, produtor e verificador diferentes e recibo SHA-256 da evidência.

## Verificação

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[CI verde no GitHub Actions]
```

Os testes cobrem: ciclo de vida completo, produtor que não pode verificar-se a si mesmo, lease ocupado e heartbeat, bloqueio sem código rejeitado, ordem S → M → L, recibos de evidência e cota fail-closed.

## Paridade com o companion Python

Paridade completa alcançada em v0.2.0 e verificada por testes em cada pacote. A matriz viva está em [docs/paridad-companion.md](docs/paridad-companion.md) e a documentação do companion Python vive em `docs/companion-python/`. Cada versão nova do GemBridge ou do companion Python se revisa e se porta em paralelo.

## Resumo em inglês

Companion em Go para o GemBridge de Lucas Mateo Tabares Franco, em paridade completa com o companion Python: 50 ferramentas MCP de workflow por stdio JSON-RPC 2.0, fila de missões com comporta de evidência verificável (relatório enlazado por hash mais registro de prova executada, verificador distinto), preflight de pacotes Xbox/Windows/Android separando checagens de metadados no servidor da prova em dispositivo, delegação zero-wait, contabilidade de cotas, ferramentas de contexto e padrões de ops. Só biblioteca padrão, binário único. O GemBridge em si é de mingzi206-gh (MIT); este companion segue o ramo original e nunca toca produção sem ordens explícitas.

## Licença

MIT. Autor: Lucas Mateo Tabares Franco. GemBridge © mingzi206-gh (MIT).
