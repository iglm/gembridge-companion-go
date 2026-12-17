<p align="center"><a href="README.md">Español</a> · <a href="README.en.md">English</a> · <a href="README.zh-CN.md">中文简体</a> · <a href="README.pt.md">Português</a> · <a href="README.fr.md">Français</a> · <a href="README.de.md">Deutsch</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.ru.md">Русский</a> · <a href="README.hi.md">हिन्दी</a></p>

<p align="center"><img src="assets/readme-hero.svg" alt="gembridge-companion-go — Lucas Mateo Tabares Franco" width="100%"></p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-16a34a?style=flat-square" alt="License: MIT"></a>
  <a href="https://github.com/iglm/gembridge-companion-go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/iglm/gembridge-companion-go/ci.yml?style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22">
  <img src="https://img.shields.io/badge/estado-v0.12.0--gembridge--v0.12.2-green?style=flat-square" alt="Estado: experimental">
</p>

<p align="center"><strong>हिन्दी</strong> · <a href="https://lucasmateo.cloud">lucasmateo.cloud</a> · <a href="https://github.com/iglm">Lucas Mateo Tabares Franco की प्रोफ़ाइल</a></p>

# gembridge-companion-go

**Lucas Mateo Tabares Franco** का GemBridge के लिए **Go** companion। Python companion (`iglm/gembridge-companion` v0.5.1) के साथ **पूर्ण समता** वाली स्वतंत्र सार्वजनिक परियोजना: **51 MCP `workflow_*` उपकरण**, सबूत द्वार के साथ मिशन कतार, zero-wait प्रतिनिधिमंडल, कोटा, संदर्भ, चेकपॉइंट और ops, एकल बाइनरी और केवल मानक लाइब्रेरी में। यह GemBridge की मूल शाखा (**mingzi206-gh** की कृति, MIT लाइसेंस) और Python companion के साथ-साथ अद्यतन होता है।

**कठोर सीमा:** इस रिपॉज़िटरी का कोड स्वयं उत्पादन से नहीं जुड़ता और क्रेडेंशियल या निजी डेटा नहीं रखता; इसे तैनात करना प्रतिवर्ती बैकअप के साथ संचालक का निर्णय है। यह आदेश भी नहीं चलाता और कंसोल, डेस्कटॉप या फ़ोन नियंत्रित नहीं करता (`allow_shell: false`): यह रिकॉर्ड और फ़ाइलें सत्यापित करता है, और असली निष्पादन उत्पादक की मशीन या डिवाइस पर होता है। सारा कोड और उदाहरण सिंथेटिक हैं।

## एक नज़र में वास्तुकला

```mermaid
flowchart LR
    A[AI क्लाइंट] --> B[GemBridge MCP]
    B --> C[Go companion - प्रायोगिक]
    C --> D[मिशन कतार<br/>लीज़ + हार्टबीट]
    C --> E[कोडित रुकावटें B-*]
    C --> F[SHA-256 सबूत]
    C --> G[उत्पादक से भिन्न<br/>सत्यापनकर्ता]
    C --> H[fail-closed कोटा]
```

## आज क्या शामिल है (v0.12.0, GemBridge v0.12.2 के साथ संगत)

v0.12.0 (2026-12-16): Chase के साथ सुपर समता अद्यतन — `workflow_chase_parity` केवल-पठन में योजना बनाता और सत्यापित करता है: भूमिकाओं के साथ swarm और उप-एजेंट, व्यक्ति-जैसी छोटी कतार, Ollama के बिना RAM के अनुसार स्थानीय मॉडल, सहायक मॉडल मानचित्र, chainlog/Merkle सत्यापन, मासिक LLM पैनल और रहस्य संपादित किए गए दृश्य विचार। विवरण: [docs/paridad-chase.md](docs/paridad-chase.md) / [EN](docs/paridad-chase.en.md)।

v0.10.0 (2026-12-15): सुरक्षित केवल-पठन बाहरी हाथ `workflow_external_hands` — वर्कस्पेस फ़ाइल निरीक्षण, नेटवर्क निदान और सीमित वेब पठन, anti-SSRF, shell/cookies/क्रेडेंशियल के बिना और OAuth/पेयरिंग छुए बिना। विवरण: [docs/manos-externas-seguras.md](docs/manos-externas-seguras.md) / [EN](docs/manos-externas-seguras.en.md)। v0.9.1 (2026-12-13): 48 उपकरण चार MCP एनोटेशन (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) को अपने असली व्यवहार के अनुसार स्पष्ट बूलियन घोषित करते हैं, M8ven जैसी MCP निर्देशिकाओं की आवश्यकता; अगली तैनाती के लिए तैयार, उत्पादन सत्यापित पुनःतैनाती तक v0.9.0 पर रहता है। v0.9.0 (2026-12-13, [docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md](docs/rotacion-respaldos-presupuesto-v090-2026-12-13.md) देखें): हर सहेजने के बाद `queue.json.bak-*` बैकअप का स्वतः रोटेशन —20 हाल के + 14 दिनों तक रोज़ 1 + 8 सप्ताह तक साप्ताहिक 1; अतिरिक्त मूल हटाने से पहले सत्यापित SHA-256 मैनिफ़ेस्ट के साथ संपीड़ित अभिलेखित होता है; जीवित कतार और पुनर्प्राप्ति प्रति अछूती; वातावरण से विन्यासयोग्य— साथ में शोर-रहित साप्ताहिक जाँच के लिए CLI `retention backups` (डिफ़ॉल्ट dry-run) और `retention budget` (प्रति निर्देशिका बाइट बजट, अधिक होने पर निकास 2)। उत्पादन में मापा गया: 428 बैकअप, बिना छँटाई जमा 346.916.047 बाइट।

v0.8.0 (2026-12-13, [docs/retencion-limpieza-v080-2026-12-13.md](docs/retencion-limpieza-v080-2026-12-13.md) देखें): CLI द्वारा सुरक्षित प्रतिधारण और सफ़ाई (`retention plan|archive|artifacts`, डिफ़ॉल्ट dry-run) —पूरे मिशन 90 दिनों के बाद या 200 से अधिक होने पर, कॉम्पैक्ट इंडेक्स और SHA-256 से सत्यापित अभिलेख के साथ जीवित कतार से बाहर अभिलेखित होते हैं; रुके/चालू कभी नहीं छुए जाते— और हैश/आकार/आयु द्वारा APK/MSIX/ZIP/EXE कलाकृतियों की सूची जहाँ केवल सटीक डुप्लिकेट या सत्यापित अभिलेखित प्रतियाँ मैनिफ़ेस्ट के साथ मिटाई जाती हैं; प्रतिस्थापित संस्करण केवल रिपोर्ट होते हैं और एकमात्र प्रति अछूती है।

v0.7.0 (2026-12-13, [docs/auditoria-evidencia-paquetes-v070-2026-12-13.md](docs/auditoria-evidencia-paquetes-v070-2026-12-13.md) देखें): सत्यापनयोग्य सबूत द्वार —जमा करने और पूरा करने के लिए SHA-256 से बँधी रिपोर्ट और निष्पादित परीक्षण रिकॉर्ड (`test_evidence`, लॉग पुनः हैश); legacy मिशन अब घोषणा से नहीं निकलता; सत्यापनकर्ता उत्पादक, लीज़ धारक और जमा करने वाले से भिन्न; खोज-वार छूट—, संदर्भ स्वच्छता (घोषित लोप के साथ सीमित/कॉम्पैक्ट सूची, सीमा वाला इतिहास और लॉग, डुप्लिकेट-रहित शुरुआत) और Xbox/Windows/Android पैकेज preflight (`workflow_package_preflight` और CLI `package-check`) जो सर्वर सत्यापित करता है उसे सबूत के साथ अंतिम डिवाइस प्रमाण से अलग करता है। उत्पादन सत्यापित पुनःतैनाती तक v0.6.0 पर रहता है।

v0.6.0 (2026-12-13, [docs/compatibilidad-gembridge-v0120-2026-12-13.md](docs/compatibilidad-gembridge-v0120-2026-12-13.md) देखें): mingzi206-gh (MIT) के GemBridge v0.12.0 के साथ सत्यापित संगतता और Python के स्थान पर उत्पादन में companion प्रक्रिया, उसी कतार के साथ और क्लाइंट पुनः पेयर किए बिना।

## पहले (v0.5.0, एक कॉल में कतार सारांश)

v0.5.0 (2026-12-13, [docs/herramientas-resumen-cola-2026-12-13.md](docs/herramientas-resumen-cola-2026-12-13.md) देखें): `workflow_queue_brief` Gemini जैसे क्लाइंटों के लिए एक ही कॉल में कतार सारांशित करता है —सटीक गिनती, कठोर बाइट बजट के नीचे घोषित लोप के साथ कॉम्पैक्ट प्रविष्टियाँ, समाप्त लीज़, तैयार Markdown और प्रति बारी ठीक एक मानव निर्णय— वैकल्पिक एकीकृत मार्ग स्वास्थ्य और CLI `queue-brief` के साथ। केवल-पठन: कभी दावा नहीं करता न क्रेडेंशियल भेजता है।

## पहले (v0.4.0, पूर्ण समता + तारबद्ध पारिस्थितिकी + लचीलापन)

v0.4.0 (योजना 2026-12-13 स्वीकृत, [docs/cableado-ecosistema-leases-v040-2026-12-13.md](docs/cableado-ecosistema-leases-v040-2026-12-13.md) देखें): 5 पारिस्थितिकी नीतियाँ पहले से असली कतार पर चलती हैं (`workflow_ops_observe` और CLI `ecosystem-eval`, `--apply` के बिना केवल-पठन), 5 मिनट की छूट और घटना के साथ प्रयासों से समाप्त लीज़ की स्वतः पुनर्प्राप्ति (तीसरी उछाल पर रुकावट `B-SIN-ACTIVIDAD`), और पुनरारंभों के बीच स्थायी शोर-रोध। घर का एकमात्र companion: Python 2026-12-13 को पूर्व बैकअप के साथ मिटाया गया।

v0.3.1 (गहरा विश्लेषण 2026-12-13, [docs/analisis-mejoras-2026-12-13.md](docs/analisis-mejoras-2026-12-13.md) देखें): `operation_id` के साथ आइडेम्पोटेंट दावा (खोई प्रतिक्रिया के बाद पुनः प्रयास दूसरा मिशन दावा नहीं करता), fsync + `.bak` बैकअप और भ्रष्टाचार पुनर्प्राप्ति के साथ टिकाऊ सहेजना, मालिक और अनाथ पुनर्प्राप्ति के साथ लॉक, और स्वस्थ मार्ग को 5xx सेवा से अलग करने वाला `route-check`।

| पैकेज | यह क्या हल करता है |
|---|---|
| `internal/server` | stdio द्वारा MCP JSON-RPC 2.0 सर्वर: 51 `workflow_*` उपकरण, read/write/mixed मोड, सबूत द्वार, प्रतिनिधिमंडल |
| `internal/missionqueue` | स्थिति मशीन के साथ बैच कतार, JSON schema v2 स्थायित्व, संशोधन, पोर्टेबल लॉक, बँधा पुनः खोलना |
| `internal/companion` | लीज़, हार्टबीट, `B-*` रुकावटों और उत्पादक से भिन्न सत्यापनकर्ता के साथ S/M/L कतार |
| `internal/contexttools` | संदर्भ चयनकर्ता, CSV प्रोफ़ाइल, diff/rollback चेकपॉइंट, सत्र पुनरारंभ + CLI |
| `internal/delegatetools` | Zero-wait प्रतिनिधिमंडल: prepare, कॉम्पैक्ट status, बाइट सीमा के साथ report |
| `internal/batchtools` | Claims validate, evidence pack, जीवित नामों के साथ prompt render |
| `internal/qualitytools` / `internal/inspectortools` | Privacy guard, CSV स्कीमा, claims ऑडिट, लिंक, DOI, दशमलव |
| `internal/quotatools` / `internal/p1tools` | चरण-वार प्रोफ़ाइल, invoice, delta read, पुनर्प्राप्ति इंडेक्स, कोटा कैलेंडर |
| `internal/opspatterns` / `internal/opsruntime` | Watchdog dry-run, fail-closed readiness, हैश से जुड़ी सुपुर्दगी रसीदें |
| `internal/templates` / `internal/blockerinbox` | 13 सामान्य टेम्पलेट और रुकावट इनबॉक्स |
| `internal/notas` | बँधे Markdown नोट: अद्वितीय ID, `[[id]]`, प्रकार-वार टेम्पलेट, लेबल, टूटे/अनाथ लिंक, बैकलिंक और उत्पन्न इंडेक्स (zk के विचार, अपना MIT कोड) |
| `internal/features` / `internal/evidence` / `internal/quota` | संलग्नक, मानदंड, निर्भरताएँ, SHA-256 रसीदें, fail-closed कोटा |
| `internal/ecosystem` | पारिस्थितिकी सुधार v0.3.0: ईमानदार प्रज्वलन, सत्यापन पुनः नियुक्ति, S/M/L रोक एक निर्णय, नवीनता न हो तो शोर-रोध मौन, हल्की शुरुआत स्मृति ([docs](docs/mejoras-ecosistema.md)) |
| `internal/queuebrief` | एक कॉल में कतार सारांश: सटीक गिनती, घोषित लोप, बाइट बजट, एकमात्र निर्णय |
| `internal/packagecheck` | Xbox/Windows/Android पैकेज preflight: पहचान, बढ़ता संस्करण, हैश द्वारा कलाकृति और एसेट; डिवाइस प्रमाण सबूत के साथ अलग |
| `internal/routehealth` | पुनः प्रयासों, जिटर के साथ बैकऑफ़ और विफलता वर्गीकरण के साथ सार्वजनिक मार्ग जाँच; खाली प्रतिक्रिया अटकी सेवा नहीं है ([घटना 2026-12-13](docs/incidente-ruta-externa-2026-12-13.md)) |
| `cmd/gembridge-companion-go` | एकल बाइनरी: MCP सर्वर (डिफ़ॉल्ट), सिंथेटिक `version`, `demo` और `ecosystem`, `context` CLI, पुनः प्रयासों और बैकऑफ़ के साथ सार्वजनिक मार्ग `route-check` |

केवल Go मानक लाइब्रेरी: शून्य बाहरी निर्भरताएँ।

## उपयोग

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

डेमो एक सिंथेटिक मिशन बनाता है, उत्पादक उसका दावा करता है, हैश वाला सबूत जोड़ता है और भिन्न सत्यापनकर्ता उसे बंद करता है। अपेक्षित आउटपुट (JSON): मिशन `M-demo`, स्थिति `terminada`, भिन्न उत्पादक और सत्यापनकर्ता और सबूत की SHA-256 रसीद।

## सत्यापन

```mermaid
flowchart LR
    A[go vet ./...] --> B[go test ./...]
    B --> C[go build]
    C --> D[demo smoke test]
    D --> E[GitHub Actions पर CI हरा]
```

परीक्षण कवर करते हैं: पूर्ण जीवन चक्र, स्वयं को सत्यापित न कर सकने वाला उत्पादक, व्यस्त लीज़ और हार्टबीट, कोड रहित रुकावट अस्वीकृत, S → M → L क्रम, सबूत रसीदें और fail-closed कोटा।

## Python companion के साथ समता

पूर्ण समता v0.2.0 में प्राप्त हुई और हर पैकेज में परीक्षणों से सत्यापित। जीवित मैट्रिक्स [docs/paridad-companion.md](docs/paridad-companion.md) में है और Python companion का दस्तावेज़ीकरण `docs/companion-python/` में रहता है। GemBridge या Python companion का हर नया संस्करण समीक्षित और साथ-साथ पोर्ट किया जाता है।

## अंग्रेज़ी सारांश

Lucas Mateo Tabares Franco का GemBridge के लिए Go companion, Python companion के साथ पूर्ण समता में: stdio JSON-RPC 2.0 द्वारा 50 MCP workflow उपकरण, सत्यापनयोग्य सबूत द्वार के साथ मिशन कतार (हैश-बँधी रिपोर्ट और निष्पादित परीक्षण रिकॉर्ड, भिन्न सत्यापनकर्ता), सर्वर मेटाडेटा जाँचों को डिवाइस प्रमाण से अलग करने वाला Xbox/Windows/Android पैकेज preflight, zero-wait प्रतिनिधिमंडल, कोटा लेखांकन, संदर्भ उपकरण और ops पैटर्न। केवल मानक लाइब्रेरी, एकल बाइनरी। GemBridge स्वयं mingzi206-gh का है (MIT); यह companion मूल शाखा का अनुसरण करता है और स्पष्ट आदेशों के बिना उत्पादन कभी नहीं छूता।

## लाइसेंस

MIT। लेखक: Lucas Mateo Tabares Franco। GemBridge © mingzi206-gh (MIT)।
