// Package chaseparity brings the GemBridge companion up to par with
// Chase (2026-12-16 super-update): swarm/subagent planning, the
// person-like filita queue, local-model advice by RAM, the auxiliary
// model map, hash-chain (chainlog) verification and visible-reasoning
// formatting. Everything here is deterministic, read-only planning and
// verification: no shell, no network, no secrets, no writes, no model
// calls. Execution stays in Chase; the companion plans and verifies.
package chaseparity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Capabilities is the parity map: what Chase gained, what the companion
// now exposes, and what deliberately never crosses this boundary.
func Capabilities() map[string]any {
	return map[string]any{
		"contract": "chase-gembridge-v1",
		"chase_version": "0.37.0",
		"chase_commit": "5364cf09923323513607212e1b3331ac2e6c2a8a",
		"chase_tanda": "tanda 2 cableada (desktopbackend/nucleo, solo Linux en esta etapa)",
		"gembridge_version": "0.12.5",
		"companion_version": "0.14.2",
		"parity": []map[string]any{
			{"chase": "herramientas en paralelo + subagentes + Swarm (M-296/M-299)", "companion": "workflow_chase_parity action=swarm_plan: descompone, detecta dependencias, asigna roles y tandas", "mode": "plan"},
			{"chase": "filita tipo persona (M-300)", "companion": "action=filita_plan: FIFO por tandas de 12, acuse y atajo rapido local", "mode": "plan"},
			{"chase": "modelo local propio sin Ollama (M-280/M-281)", "companion": "action=local_model: recomendacion por RAM probada en espanol", "mode": "advice"},
			{"chase": "auxiliares locales y por categoria (M-291/M-292)", "companion": "action=auxiliaries: mapa de 11 clases, local primero", "mode": "advice"},
			{"chase": "blockchain chainlog (M-301)", "companion": "action=chainlog_verify: verifica cadena de hashes JSONL y raiz Merkle", "mode": "verify"},
			{"chase": "panel LLM mensual + tesoros OpenRouter (M-294/M-295)", "companion": "action=panel_llm: como decidir por trabajo, sin precios congelados", "mode": "advice"},
			{"chase": "reasoning visible (M-290)", "companion": "action=reasoning_format: bloque Pensamientos con secretos redactados", "mode": "format"},
			{"chase": "60 herramientas locales nuevas, 12 familias (M-304)", "companion": "action=local_tools_60: catalogo completo por familia, 0 tokens, sin red ni shell", "mode": "catalog"},
			{"chase": "cola inteligente organizar primero (M-311)", "companion": "action=smart_queue: orden urgente, reanudar, desbloqueo, facil S-M-L, FIFO con porque", "mode": "plan"},
			{"chase": "offline de campo con reserva local (M-315)", "companion": "action=offline_plan: pregunta, respeta el no, fallback API a modelo local", "mode": "plan"},
			{"chase": "negocios y trading paper (M-316)", "companion": "action=biz_trading: CPM/PERT/valor ganado/KPI y trading paper sin dinero real", "mode": "advice"},
			{"chase": "diseno bacteriano espora/CRISPR/plasmidos/quimiotaxis (M-258)", "companion": "action=bacteriano: mapa de los 4 flujos cableados y sus guardias", "mode": "advice"},
			{"chase": "nunca devolver la tarea: oro, documento e imagen (M-317/M-318/M-319)", "companion": "action=never_return: regla y regresiones de los casos exactos de Lucas", "mode": "verify"},
			{"chase": "mas libertad IA con presupuesto duro (M-320, v0.22.3)", "companion": "action=freedom: perfiles frecuente/abierto/profundo, encadenar herramientas, confirmar solo lo consecuente", "mode": "advice"},
			{"chase": "tanda 2 cableada v0.37.0: perfiles aislados, diff, mini-app fertilizante, contraste WCAG, modo ligero, desktop local con token", "companion": "action=tanda2: espejo determinista de solo lectura (perfil/diff/fertilizante/contraste/modo) + mapa desktop local", "mode": "verify"},
			{"chase": "encargos Chase<->Gemini", "companion": "workflow_chase_encargos (existente)", "mode": "wire"},
			{"chase": "manos externas seguras", "companion": "workflow_external_hands (existente)", "mode": "read"},
		},
		"never": []string{
			"secretos, claves o tokens (ni pedirlos ni repetirlos)",
			"shell, consola, escritorio o celular",
			"escritura, borrado, pagos, publicacion o envios sin confirmacion del dueno",
			"datos personales o de campo en cadena publica: solo huellas con sal",
			"depender de GemBridge: Chase sigue completo sin el; esto es mano externa opcional",
		},
		"truth": "Chase si usa IA, extremadamente eficientemente: herramientas locales a 0 tokens primero, modelo solo donde aporta lenguaje.",
	}
}

var dependencyHints = []string{"luego", "despues", "después", "con eso", "con el resultado", "a partir de", "una vez", "cuando termine", "depende", "basado en lo anterior"}
var consequentialHints = []string{"borra", "elimina", "envia", "envía", "paga", "publica", "radica", "firma", "compra", "transfiere"}
var roles = []string{"investigacion", "estrategia", "ejecucion", "oposicion", "optimizacion", "control de calidad"}

// SwarmPlan decomposes tasks into a parallel/serial plan with roles.
// Max 12 subtasks per batch; consequential tasks are held for owner
// confirmation and never scheduled inside the swarm.
func SwarmPlan(tasks []string, ramGB float64) (map[string]any, error) {
	clean := cleanTasks(tasks)
	if len(clean) == 0 {
		return nil, fmt.Errorf("tasks is required (list of subtasks)")
	}
	workers := 4
	if ramGB >= 8 {
		workers = 8
	} else if ramGB > 0 && ramGB < 2 {
		workers = 2
	}
	var batches []map[string]any
	held := []string{}
	for start := 0; start < len(clean); start += 12 {
		end := start + 12
		if end > len(clean) {
			end = len(clean)
		}
		var subs []map[string]any
		serial := false
		for i, t := range clean[start:end] {
			low := strings.ToLower(t)
			dep := containsAny(low, dependencyHints)
			if dep {
				serial = true
			}
			cons := containsAny(low, consequentialHints)
			if cons {
				held = append(held, t)
			}
			subs = append(subs, map[string]any{
				"n": start + i + 1, "task": t, "role": roles[(start+i)%len(roles)],
				"depends_on_previous": dep, "consequential_held": cons,
			})
		}
		mode := "paralelo"
		if serial {
			mode = "serie (dependencias detectadas)"
		}
		batches = append(batches, map[string]any{"batch": start/12 + 1, "mode": mode, "subtasks": subs})
	}
	return map[string]any{
		"announce":           fmt.Sprintf("🐝 Despliego automáticamente %d subagentes en paralelo", min(len(clean), workers)),
		"workers":            workers,
		"max_per_batch":      12,
		"batches":            batches,
		"held_for_owner":     held,
		"budget_rule":        "presupuesto diario comprobado por adelantado antes de gastar; el techo real es el presupuesto, no un cupo fijo",
		"producer_not_judge": "quien produce no se aprueba: control de calidad y oposicion son roles distintos",
	}, nil
}

// FilitaPlan orders an avalanche FIFO in batches of 12 with the
// person-like acknowledgement and the fast-local shortcut declared.
func FilitaPlan(tasks []string, current string) (map[string]any, error) {
	clean := cleanTasks(tasks)
	if len(clean) == 0 {
		return nil, fmt.Errorf("tasks is required (list of requests in arrival order)")
	}
	if len(clean) > 20 {
		return map[string]any{
			"accepted": false,
			"reason":   fmt.Sprintf("filita llena: %d pedidos, tope 20 encoladas; nada se pierde, espera a que avance", len(clean)),
			"queued":   clean[:20], "overflow": clean[20:],
		}, nil
	}
	var queue []map[string]any
	for i, t := range clean {
		queue = append(queue, map[string]any{"puesto": i + 1, "task": t, "batch": i/12 + 1})
	}
	ack := "🐶 Ando terminando esta misión; una vez terminada sigo con lo que me pides: quedó en la filita, no se pierde y no te bloqueo."
	if strings.TrimSpace(current) != "" {
		ack = fmt.Sprintf("🐶 Ando terminando esta misión: «%s». Una vez terminada sigo con lo que me pides: quedó en la filita en el puesto 1, no se pierde y no te bloqueo.", current)
	}
	return map[string]any{
		"accepted": true, "ack": ack, "current": current, "queue": queue,
		"rule":          "una mision a la vez sin activarse como loco; el Swarm paraleliza dentro de cada mision; al terminar cada una se avisa cual sigue",
		"fast_shortcut": "lo rapido y local (cuenta, conversion, hash, hora, fecha, estado) se resuelve de una a 0 tokens sin parar el proceso; comandos /... encolan y corren enteros",
		"commands":      []string{"filita", "¿qué estás haciendo?", "cancela la filita"},
	}, nil
}

// LocalModelAdvice mirrors Chase's tested-by-RAM recommendation.
// Chase downloads the model and its own engine; no Ollama required.
func LocalModelAdvice(ramGB float64) (map[string]any, error) {
	if ramGB <= 0 {
		return nil, fmt.Errorf("ram_gb must be > 0")
	}
	base := map[string]any{
		"ram_gb": ramGB, "engine": "motor propio de Chase (llama.cpp fijado, MIT, verificado por SHA-256); sin Ollama ni programas externos",
		"how": "en Chase: «modelo local» y luego «descárgalo», igual en terminal, Telegram, desktop y WhatsApp",
	}
	switch {
	case ramGB < 2:
		base["recommended"] = "ninguno local: API o determinista (menos de 2 GB)"
	case ramGB < 4:
		base["recommended"] = "Qwen2.5 0.5B"
		base["license"] = "Apache-2.0"
		base["spanish_test"] = "4/5"
		base["download_mb"] = 491
	default:
		base["recommended"] = "Qwen2.5 1.5B (el equilibrio)"
		base["license"] = "Apache-2.0"
		base["spanish_test"] = "4/5"
		base["download_mb"] = 1117
	}
	base["retired"] = "Qwen2.5 3B retirado: licencia solo investigacion, sin uso comercial"
	return base, nil
}

// Auxiliaries is the 11-class auxiliary map: local deterministic first,
// main model second, auxiliaries last; local where the own engine runs.
func Auxiliaries() map[string]any {
	classes := []map[string]any{
		{"class": "text", "does": "resumir, extraer, clasificar texto", "local": true},
		{"class": "decisions", "does": "clasificar y decidir rutas simples", "local": true},
		{"class": "embeddings", "does": "vectores para memoria semantica", "local": true},
		{"class": "rerank", "does": "reordenar candidatos de busqueda", "local": true, "note": "BM25 local + reorden del auxiliar de decisiones"},
		{"class": "image", "does": "ver imagenes (vision)", "local": false, "note": "nunca heredar un modelo solo-texto: no se finge ver"},
		{"class": "image_generation", "does": "generar/editar imagenes y portadas", "local": false},
		{"class": "video_generation", "does": "generar video", "local": false, "note": "fuera del paquete por defecto por costo por segundo"},
		{"class": "speech", "does": "texto a voz", "local": false},
		{"class": "transcription", "does": "audio a texto", "local": false},
		{"class": "audio_decision", "does": "decidir sobre audio", "local": false},
		{"class": "video", "does": "entender video", "local": false},
	}
	return map[string]any{
		"definition": "un auxiliar es un especialista en una sola clase de trabajo que Chase llama solo cuando ese trabajo aparece y lo local no alcanza",
		"layers":     []string{"1 herramientas locales deterministas (0 tokens)", "2 modelo principal", "3 auxiliares al final"},
		"classes":    classes,
		"rule":       "lo local primero; API solo si lo local no alcanza; sin configurar degrada limpio a local",
	}
}

// PanelLLM is the decision guide over the monthly LLM panel without
// freezing prices: Chase reads the live catalog before spending.
func PanelLLM() map[string]any {
	return map[string]any{
		"panel": "iglm/chase docs/panel-llm-mensual.md (774 modelos, actualizacion automatica dia 1 de cada mes)",
		"decide": []map[string]any{
			{"work": "diario", "pick": "openrouter/auto o modelo local segun RAM"},
			{"work": "codigo fuerte", "pick": "routers de codigo (auto-code / pareto-code)"},
			{"work": "sin plata", "pick": "modelos :free por clase (modo declarado, nunca defecto silencioso)"},
			{"work": "sin afan", "pick": "modelos :batch a mitad de precio (libros, indices, traducciones)"},
			{"work": "resumir/extraer/clasificar", "pick": "especialistas de contexto largo baratos"},
			{"work": "investigar con citas", "pick": "modelos con busqueda web y citas"},
			{"work": "memoria", "pick": "embeddings + rerank, locales primero"},
			{"work": "sin internet", "pick": "modelo local con motor propio de Chase"},
		},
		"treasures": []string{"routers", "gratis por clase", "batch mitad de precio", "cache de prompt", "pesos abiertos descargables", "variantes privadas :tee"},
		"honest":    "estar en el panel no prueba calidad en espanol modelo por modelo; precios cambian y se leen en vivo antes de gastar",
	}
}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(api[_-]?key|token|secret|password|clave)\s*[:=]\s*\S+`),
	regexp.MustCompile(`sk-[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`(?i)bearer\s+\S+`),
}

// ReasoningFormat wraps visible thoughts with secrets redacted.
func ReasoningFormat(thoughts string) (map[string]any, error) {
	t := strings.TrimSpace(thoughts)
	if t == "" {
		return nil, fmt.Errorf("thoughts is required")
	}
	redacted := t
	for _, re := range secretPatterns {
		redacted = re.ReplaceAllString(redacted, "[redactado]")
	}
	return map[string]any{
		"block": "🧠 Pensamientos\n" + redacted,
		"rule":  "encendido por defecto; apagable diciendo «oculta tu razonamiento»; secretos redactados y fuera del hilo",
	}, nil
}

// ChainlogVerify verifies a hash-chained JSONL ledger: each line is a
// JSON object with "prev" and "hash" where hash = sha256(prev + body)
// and body is the line without the hash field, keys sorted. It detects
// edits, deletions and reordering. Only digests travel; never content
// beyond what the caller already holds.
func ChainlogVerify(lines []string) (map[string]any, error) {
	clean := cleanTasks(lines)
	if len(clean) == 0 {
		return nil, fmt.Errorf("lines is required (JSONL chain entries)")
	}
	prev := ""
	var leaves []string
	for i, line := range clean {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			return map[string]any{"ok": false, "at": i + 1, "reason": "JSON invalido"}, nil
		}
		hash, _ := obj["hash"].(string)
		p, _ := obj["prev"].(string)
		if hash == "" {
			return map[string]any{"ok": false, "at": i + 1, "reason": "falta hash"}, nil
		}
		if p != prev {
			return map[string]any{"ok": false, "at": i + 1, "reason": "prev no enlaza con la entrada anterior (borrado o reordenado)"}, nil
		}
		delete(obj, "hash")
		body, err := canonicalJSON(obj)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(prev + body))
		if hex.EncodeToString(sum[:]) != hash {
			return map[string]any{"ok": false, "at": i + 1, "reason": "hash no coincide (entrada editada)"}, nil
		}
		leaves = append(leaves, hash)
		prev = hash
	}
	return map[string]any{
		"ok": true, "entries": len(clean), "head": prev,
		"merkle_root": merkleRoot(leaves),
		"note":        "solo viajan huellas; anclaje OpenTimestamps en Bitcoin es opt-in y gratis, nunca contenido ni datos personales",
	}, nil
}

// ChainHash computes the hash for a new entry body (helper for tests
// and for producers that want the companion to check their math).
func ChainHash(prev string, body map[string]any) (string, error) {
	b, err := canonicalJSON(body)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(prev + b))
	return hex.EncodeToString(sum[:]), nil
}

func merkleRoot(leaves []string) string {
	if len(leaves) == 0 {
		return ""
	}
	level := append([]string{}, leaves...)
	for len(level) > 1 {
		var next []string
		for i := 0; i < len(level); i += 2 {
			right := level[i]
			if i+1 < len(level) {
				right = level[i+1]
			}
			sum := sha256.Sum256([]byte(level[i] + right))
			next = append(next, hex.EncodeToString(sum[:]))
		}
		level = next
	}
	return level[0]
}

func canonicalJSON(obj map[string]any) (string, error) {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteString("{")
	for i, k := range keys {
		if i > 0 {
			sb.WriteString(",")
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(obj[k])
		if err != nil {
			return "", err
		}
		sb.Write(kb)
		sb.WriteString(":")
		sb.Write(vb)
	}
	sb.WriteString("}")
	return sb.String(), nil
}

func cleanTasks(tasks []string) []string {
	var out []string
	for _, t := range tasks {
		if s := strings.TrimSpace(t); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func containsAny(s string, hints []string) bool {
	for _, h := range hints {
		if strings.Contains(s, h) {
			return true
		}
	}
	return false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// LocalTools60 is the M-304 catalog: 60 new local tools in 12 families,
// deterministic, offline, zero tokens. Names match Chase v0.22.3 docs.
func LocalTools60() map[string]any {
	families := []map[string]any{
		{"family": "hogar, cocina y compras", "tools": []string{"escalar-receta", "comparador-precio-unitario", "inventario-vencimientos", "costo-porcion", "lista-mercado-agrupada"}},
		{"family": "campo, agua y terreno", "tools": []string{"caudal-riego", "lluvia-captacion-techo", "mezcla-aspersora", "area-poligono-coordenadas", "pendiente-terreno"}},
		{"family": "negocio y ventas", "tools": []string{"precio-venta-margen", "punto-reorden", "abc-inventario", "cotizacion-items", "conversion-ventas"}},
		{"family": "datos y oficina", "tools": []string{"csv-a-json", "json-a-csv", "ordenar-csv-columna", "filtrar-csv-igual", "perfil-csv-vacios"}},
		{"family": "texto y documentos", "tools": []string{"ordenar-lineas-texto", "numerar-lineas", "reemplazar-texto", "iniciales-nombre", "envolver-texto"}},
		{"family": "codigo y web", "tools": []string{"color-hex-rgb-hsl", "contraste-wcag", "subred-cidr", "semver-comparar", "query-string-parse"}},
		{"family": "tiempo y productividad", "tools": []string{"pomodoro-plan", "priorizar-ice", "estimacion-pert", "capacidad-semana", "vencimientos-ordenados"}},
		{"family": "finanzas personales", "tools": []string{"presupuesto-503020", "fondo-emergencia", "suscripciones-anual", "precio-hora-servicio", "flujo-caja-simple"}},
		{"family": "educacion y estudio", "tools": []string{"nota-necesaria", "asistencia-porcentaje", "plan-repaso-espaciado", "tiempo-lectura-libro", "escala-notas"}},
		{"family": "viajes y movilidad", "tools": []string{"distancia-coordenadas", "reparto-combustible", "costo-parqueadero", "velocidad-tramos", "presupuesto-peajes"}},
		{"family": "seguridad y privacidad", "tools": []string{"entropia-clave", "enmascarar-pii", "detectar-pii", "permisos-unix", "riesgo-url"}},
		{"family": "energia y ambiente", "tools": []string{"consumo-electrico", "bateria-respaldo", "panel-solar-estimado", "agua-tanque-dias", "huella-km-factor"}},
	}
	total := 0
	for _, f := range families {
		total += len(f["tools"].([]string))
	}
	return map[string]any{"total": total, "families": families, "tokens": 0, "network": false, "shell": false,
		"honest": "ninguna inventa precios, tasas ni factores: los declara el usuario o se marcan estimacion"}
}

// SmartQueue is the M-311 ordering rule, explained in plain Spanish.
func SmartQueue() map[string]any {
	return map[string]any{"rule": "organizar primero, ejecutar despues",
		"order": []string{"1 urgente primero", "2 pausada lista se reanuda antes de abrir trabajo nuevo",
			"3 quien desbloquea 2 o mas va antes aunque sea grande", "4 facil primero S, M, L",
			"5 quien desbloquea mas", "6 FIFO en empate"},
		"never": "nunca reclamar dependencias sin completar; bloqueado, espera y ciclos se declaran con motivo sin frenar el resto"}
}

// OfflinePlan is M-315: prepared offline without forcing a download.
func OfflinePlan() map[string]any {
	return map[string]any{"ask_first": true, "respect_no": true,
		"flow": []string{"decir prepárame para offline pregunta antes de descargar",
			"si acepta, el modelo local queda como reserva sin tocar la API",
			"con internet responde la API con fallback; sin senal cae por ultimo en el modelo local",
			"si dice no, se recuerda el no y no se insiste"},
		"routers": "9Router/OmniRoute locales solo cuotas legitimas propias, sin rotar cuentas ni evadir terminos"}
}

// BizTrading is M-316: business analytics plus paper trading, no real money.
func BizTrading() map[string]any {
	return map[string]any{
		"business": []string{"ruta critica CPM con holguras y ciclos", "PERT", "valor ganado CPI/SPI/EAC",
			"salud de proyecto con reglas visibles", "KPI con semaforo contra meta", "Pareto/ABC y RFM desde CSV local",
			"punto de equilibrio y margen"},
		"trading_paper": []string{"oro, petroleo, EUR/USD, USD/COP, ADA, TRX, BNB", "temporalidades 4h/1h primero",
			"indicadores solo lectura; EAs MT4/MT5 ejecutan solo instrucciones confirmadas",
			"correlacion Pearson/Spearman y franjas de calendario del usuario",
			"linea base AR(p) declarada honestamente, walk-forward sin fuga de futuro",
			"registro paper con spread, comision, deslizamiento y kill switch"},
		"hard_limits": "cero dinero real, cero promesas de ganancia, confirmacion especifica por operacion"}
}

// Bacteriano is M-258: the four wired microbe flows and their guards.
func Bacteriano() map[string]any {
	return map[string]any{"flows": []map[string]any{
		{"name": "espora", "does": "guarda estado minimo sin claves con checksum SHA-256; germinar rechaza copias alteradas"},
		{"name": "CRISPR", "does": "puerta de seguridad que aprende huellas de patrones malos y caza reincidencias"},
		{"name": "plasmidos", "does": "habilidades solo con huella correcta y capacidades permitidas por el huesped"},
		{"name": "quimiotaxis", "does": "cadena de respaldo: endpoint sano atrae, enfriamiento repele, reserva offline ultima"},
	}, "commands": []string{"estado bacteriano", "haz espora", "germina la espora"}, "tokens": 0}
}

// NeverReturn is M-317/M-318/M-319: Chase executes, never hands work back.
func NeverReturn() map[string]any {
	return map[string]any{"rule": "nunca devolver la tarea al usuario ni pedirle repetir el pedido",
		"cases": []map[string]any{
			{"case": "puedes analizar el oro, esta en tendencia al alza o ala baja?", "does": "busca solo precio actual y tendencia semanal/mensual y responde citado"},
			{"case": "documento de Telegram + segun este documento", "does": "lee los bytes, guarda el ultimo documento del hilo y responde desde fragmentos; una ruta /tmp nunca es comando"},
			{"case": "imagen sin auxiliar configurado", "does": "entrega SVG local ahora o texto listo; nunca repiteme el pedido"},
		},
		"confirm_only": "lo consecuente: borrar, enviar, pagar, publicar, firmar"}
}

// Freedom is M-320 in Chase v0.22.3: more AI freedom, hard budget kept.
func Freedom() map[string]any {
	return map[string]any{"profiles": []map[string]any{
		{"name": "frecuente", "input_tokens": 2000, "output_tokens": 500, "note": "lo frecuente local a 0 tokens"},
		{"name": "abierto", "input_tokens": 4000, "output_tokens": 1500, "note": "perfil por defecto v0.22.3"},
		{"name": "profundo", "input_tokens": 8000, "output_tokens": 3000, "note": "trabajo con sustancia, aviso de costo"},
	}, "daily_cap_tokens": 50000,
		"behavior": []string{"buscar solo y responder citado", "encadenar herramientas en un turno",
			"local primero, auxiliar solo cuando lo local no alcanza", "confirmar solo lo consecuente",
			"si la busqueda falla, respaldo limpio sin devolver trabajo"}}
}

// Tanda2 mirrors Chase 0.37.0 tanda 2 (commit
// 5364cf09923323513607212e1b3331ac2e6c2a8a) as read-only planning and
// verification: isolated profiles (personal/finca/trabajo), line diff,
// fertilizer mini-app, WCAG contrast and light mode by RAM, plus the
// local desktop routes map. Deterministic, zero tokens, no shell, no
// network, no secrets, no writes; execution stays in Chase. Honest
// limits from Chase itself: real hardware/engine, Android keystore and
// signing stay blocked or cancelled and are never faked here.
func Tanda2(profile, before, after, colorA, colorB string, kgPerHa, hectares, ramGB float64) (map[string]any, error) {
	profile = strings.ToLower(strings.TrimSpace(profile))
	if profile == "" {
		profile = "personal"
	}
	switch profile {
	case "personal", "finca", "trabajo":
	default:
		return nil, fmt.Errorf("perfil inexistente: %s (personal, finca o trabajo)", profile)
	}
	if ramGB == 0 {
		ramGB = 4
	}
	if ramGB < 0 {
		return nil, fmt.Errorf("ram_gb must be > 0")
	}
	mode := map[string]any{"nombre": "normal", "contexto_tokens": 64000, "concurrencia": 4,
		"animaciones": true, "miniaturas": true, "precarga_modelos": true}
	if ramGB <= 4 {
		mode = map[string]any{"nombre": "ligero", "contexto_tokens": 8000, "concurrencia": 1,
			"animaciones": false, "miniaturas": false, "precarga_modelos": false}
	}
	out := map[string]any{
		"chase_version": "0.37.0",
		"chase_commit":  "5364cf09923323513607212e1b3331ac2e6c2a8a",
		"tanda":         "tanda 2 cableada al binario y desktop (desktopbackend/nucleo), solo Linux en esta etapa",
		"perfil":        profile,
		"perfiles":      []string{"personal", "finca", "trabajo"},
		"aislamiento":   "los datos de cada perfil quedan aislados de los demas perfiles",
		"modo":          mode,
		"ram_gb":        ramGB,
		"desktop_local": []string{"notas", "preview", "memoria", "proyecto", "perfil"},
		"desktop_regla": "rutas desktop locales con token; el companion solo mapea, no sirve ni escribe",
		"honesto":       "hardware/motor real, keystore Android y firma siguen bloqueados o cancelados en Chase; no se fingen",
		"tokens":        0,
	}
	if before != "" || after != "" {
		diff, err := diffLines(before, after)
		if err != nil {
			return nil, err
		}
		out["diff"] = diff
	}
	if kgPerHa != 0 || hectares != 0 {
		if kgPerHa < 0 || hectares <= 0 {
			return nil, fmt.Errorf("dosis o area invalida")
		}
		out["fertilizante"] = map[string]any{
			"kg_por_ha": kgPerHa, "hectareas": hectares, "total_kg": kgPerHa * hectares}
	}
	if (colorA == "") != (colorB == "") {
		return nil, fmt.Errorf("contraste exige color_a y color_b (#RRGGBB)")
	}
	if colorA != "" {
		ratio, err := contrastWCAG(colorA, colorB)
		if err != nil {
			return nil, err
		}
		out["contraste"] = map[string]any{
			"color_a": colorA, "color_b": colorB, "ratio": ratio,
			"pasa_aa_texto_normal": ratio >= 4.5, "minimo_aa": 4.5}
	}
	return out, nil
}

func diffLines(before, after string) ([]string, error) {
	split := func(s string) []string {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		if s == "" {
			return nil
		}
		return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	}
	a, b := split(before), split(after)
	if len(a) > 500 || len(b) > 500 {
		return nil, fmt.Errorf("diff acotado a 500 lineas por texto")
	}
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, " "+a[i])
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, "-"+a[i])
			i++
		default:
			out = append(out, "+"+b[j])
			j++
		}
	}
	for ; i < len(a); i++ {
		out = append(out, "-"+a[i])
	}
	for ; j < len(b); j++ {
		out = append(out, "+"+b[j])
	}
	return out, nil
}

func contrastWCAG(hexA, hexB string) (float64, error) {
	la, err := luminance(hexA)
	if err != nil {
		return 0, err
	}
	lb, err := luminance(hexB)
	if err != nil {
		return 0, err
	}
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05), nil
}

func luminance(h string) (float64, error) {
	h = strings.TrimPrefix(strings.TrimSpace(h), "#")
	if len(h) != 6 {
		return 0, fmt.Errorf("color no es #RRGGBB: %s", h)
	}
	var rgb [3]float64
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		if err != nil {
			return 0, fmt.Errorf("color no es #RRGGBB: %s", h)
		}
		c := float64(v) / 255
		if c <= 0.03928 {
			rgb[i] = c / 12.92
		} else {
			rgb[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2], nil
}
