# Mejoras de ecosistema (v0.3.0)

Cinco políticas aprendidas operando GemBridge en producción, implementadas
en `internal/ecosystem` como lógica determinista y probada (solo biblioteca
estándar, sin red ni credenciales). Crédito: GemBridge es obra de
mingzi206-gh, licencia MIT; este companion es de Lucas Mateo Tabares Franco.

| # | Problema vivido | Política implementada |
|---|---|---|
| 1 | El tablero registra bien pero no despierta trabajadores dormidos; fingir autonomía rompe confianza | **Ignición honesta** (`IgnitionNotices`): un solo aviso accionable por trabajador dormido con misión lista y autorización, con prompt listo para pegar y `Autonomous=false` siempre. Sin misión lista = libre, no alerta |
| 2 | Verificaciones colgadas esperando un verificador que no despierta | **Reasignación** (`ReassignStaleVerifications`): verificador inactivo → agente activo menos cargado, distinto del productor. Sin reemplazo: queda `Pending` explícito, nunca cerrada en silencio |
| 3 | Avalanchas de encargos que se pierden o compiten | **Contención** (`Contain`): orden S→M→L FIFO, límite WIP, nada se descarta ni se mezcla, y máximo **una** decisión humana a la vez |
| 4 | Ruido: alertas repetidas y avisos sin novedad | **Anti-ruido** (`NoiseFilter`): mismo hash de estado = silencio aunque pase la ventana; cambio dentro de la ventana espera; horario silencioso difiere, no pierde |
| 5 | Arranque pesado: cada agente leyendo todo el cerebro | **Memoria liviana** (`BuildStartupPack`): reglas + resumen de cola + punteros bajo presupuesto duro de bytes; el detalle se lee bajo demanda y todo recorte se declara |

## Uso

```bash
go run ./cmd/gembridge-companion-go ecosystem   # demo sintética de las 5 políticas (JSON)
go test ./internal/ecosystem/                   # pruebas de las 5 políticas
```

La demo usa solo datos sintéticos y no toca producción, emparejamientos ni
la cola real. Las 46 herramientas MCP `workflow_*` de la paridad v0.2.0 no
cambian: estas políticas viven en la capa companion/CLI y se actualizan a
la par con la rama original de GemBridge y con el companion Python.
