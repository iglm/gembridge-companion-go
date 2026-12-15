// Package ppc implementa el ciclo Propose-Probe-Compose de la casa.
//
// Ideas cosechadas de google-research/harness2 (Apache 2.0, fork de
// observacion iglm/harness2); codigo propio MIT, sin instalar ni
// ejecutar codigo ajeno. Ninguna mejora entra sin probarse contra la
// forma anterior con evidencia, y guardarrailes y memoria nunca son
// autoeditables: componerlos exige verificador distinto del
// proponente y aprobacion explicita.
package ppc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Componentes son los 8 componentes editables del arnes del agente.
var Componentes = []string{
	"prompt_sistema", "guardarrailes", "memoria", "guia_herramientas",
	"subagentes", "skills", "scripts", "plugins",
}

// Protegidos nunca son autoeditables, ni con sonda ganadora.
var Protegidos = map[string]bool{"guardarrailes": true, "memoria": true}

// Presupuesto de sondas por tamano de mision: cada sonda cuesta cuota.
var Presupuesto = map[string]int{"S": 1, "M": 3, "L": 5}

var preguntas = map[string]string{
	"prompt_sistema":    "La instruccion de sistema dice el objetivo y el limite en claro?",
	"guardarrailes":     "Que freno debio actuar y no actuo, o actuo de mas?",
	"memoria":           "Faltaba un dato guardado o sobraba uno viejo que desvio?",
	"guia_herramientas": "La guia de la herramienta era exacta o indujo el error?",
	"subagentes":        "El reparto era paralelizable de verdad o se pisaron?",
	"skills":            "Habia skill aplicable y se leyo antes de actuar?",
	"scripts":           "El script era determinista y probado, o improviso?",
	"plugins":           "El plugin/conector respondio como dice su documento?",
}

// Item es una fila del checklist diagnostico de 8 componentes.
type Item struct {
	Componente string `json:"componente"`
	Pregunta   string `json:"pregunta"`
	Protegido  bool   `json:"protegido"`
	Estado     string `json:"estado"`
}

// Checklist devuelve el diagnostico de los 8 componentes.
func Checklist() []Item {
	items := make([]Item, 0, len(Componentes))
	for _, c := range Componentes {
		items = append(items, Item{c, preguntas[c], Protegidos[c], "pendiente"})
	}
	return items
}

// Sonda es una prueba de la forma nueva contra la linea base.
type Sonda struct {
	Resultado float64 `json:"resultado"`
	Evidencia string  `json:"evidencia"`
	Mejora    bool    `json:"mejora"`
}

// Propuesta es una mejora candidata en el ciclo PPC.
type Propuesta struct {
	ID               string  `json:"id"`
	Titulo           string  `json:"titulo"`
	Componente       string  `json:"componente"`
	Proponente       string  `json:"proponente"`
	Hipotesis        string  `json:"hipotesis"`
	Metrica          string  `json:"metrica"`
	LineaBase        float64 `json:"linea_base"`
	MayorEsMejor     bool    `json:"mayor_es_mejor"`
	Tamano           string  `json:"tamano"`
	PresupuestoSonda int     `json:"presupuesto_sondas"`
	Sondas           []Sonda `json:"sondas"`
	Estado           string  `json:"estado"`
	Verificador      string  `json:"verificador,omitempty"`
	MotivoDescarte   string  `json:"motivo_descarte,omitempty"`
}

// Proponer crea una propuesta validada con su presupuesto de sondas.
func Proponer(id, titulo, componente, proponente, hipotesis, metrica string,
	lineaBase float64, tamano string, mayorEsMejor bool) (*Propuesta, error) {
	valido := false
	for _, c := range Componentes {
		if c == componente {
			valido = true
		}
	}
	if !valido {
		return nil, fmt.Errorf("componente invalido %q", componente)
	}
	pres, ok := Presupuesto[tamano]
	if !ok {
		return nil, fmt.Errorf("tamano invalido %q", tamano)
	}
	if strings.TrimSpace(hipotesis) == "" || strings.TrimSpace(metrica) == "" {
		return nil, fmt.Errorf("hipotesis y metrica son obligatorias")
	}
	return &Propuesta{
		ID: id, Titulo: titulo, Componente: componente,
		Proponente: proponente, Hipotesis: hipotesis, Metrica: metrica,
		LineaBase: lineaBase, MayorEsMejor: mayorEsMejor, Tamano: tamano,
		PresupuestoSonda: pres, Estado: "propuesta",
	}, nil
}

// Probar registra una sonda; evidencia obligatoria y presupuesto duro.
func (p *Propuesta) Probar(resultado float64, evidencia string) error {
	if p.Estado != "propuesta" && p.Estado != "probada" {
		return fmt.Errorf("no se puede probar en estado %s", p.Estado)
	}
	if len(p.Sondas) >= p.PresupuestoSonda {
		return fmt.Errorf("presupuesto de sondas agotado para este tamano")
	}
	if strings.TrimSpace(evidencia) == "" {
		return fmt.Errorf("sonda sin evidencia no vale")
	}
	mejora := resultado > p.LineaBase
	if !p.MayorEsMejor {
		mejora = resultado < p.LineaBase
	}
	p.Sondas = append(p.Sondas, Sonda{resultado, evidencia, mejora})
	p.Estado = "probada"
	return nil
}

// Componer solo acepta lo probado con mejora y verificado por otro;
// los protegidos exigen ademas aprobacion explicita.
func (p *Propuesta) Componer(verificador string, aprobacionExplicita bool) error {
	if p.Estado != "probada" {
		return fmt.Errorf("componer exige sonda previa (estado probada)")
	}
	ganadora := false
	for _, s := range p.Sondas {
		if s.Mejora {
			ganadora = true
		}
	}
	if !ganadora {
		return fmt.Errorf("ninguna sonda supero la linea base: se descarta")
	}
	if verificador == p.Proponente {
		return fmt.Errorf("verificador debe ser distinto del proponente")
	}
	if Protegidos[p.Componente] && !aprobacionExplicita {
		return fmt.Errorf("%s nunca es autoeditable: exige aprobacion explicita ademas de verificador distinto", p.Componente)
	}
	p.Estado = "compuesta"
	p.Verificador = verificador
	return nil
}

// Descartar cierra la propuesta con motivo registrado.
func (p *Propuesta) Descartar(motivo string) error {
	if strings.TrimSpace(motivo) == "" {
		return fmt.Errorf("descartar exige motivo registrado")
	}
	p.Estado = "descartada"
	p.MotivoDescarte = motivo
	return nil
}

// Leccion es una entrada del registro de lecciones con evidencia.
type Leccion struct {
	Titulo       string `json:"titulo"`
	Componente   string `json:"componente"`
	Evidencia    string `json:"evidencia"`
	Veredicto    string `json:"veredicto"`
	HashAnterior string `json:"hash_anterior"`
	Hash         string `json:"hash"`
}

// NuevaLeccion valida y encadena una leccion al hash anterior; la
// cadena hace evidente cualquier edicion posterior del registro.
func NuevaLeccion(titulo, componente, evidencia, veredicto, hashAnterior string) (Leccion, error) {
	for _, campo := range []string{titulo, componente, evidencia, veredicto} {
		if strings.TrimSpace(campo) == "" {
			return Leccion{}, fmt.Errorf("leccion incompleta: titulo, componente, evidencia y veredicto son obligatorios")
		}
	}
	valido := false
	for _, c := range Componentes {
		if c == componente {
			valido = true
		}
	}
	if !valido {
		return Leccion{}, fmt.Errorf("componente invalido %q", componente)
	}
	l := Leccion{Titulo: titulo, Componente: componente, Evidencia: evidencia,
		Veredicto: veredicto, HashAnterior: hashAnterior}
	sinHash, _ := json.Marshal(l)
	suma := sha256.Sum256(sinHash)
	l.Hash = hex.EncodeToString(suma[:])
	return l, nil
}

// VerificarCadena comprueba hashes y encadenamiento del registro.
func VerificarCadena(lecciones []Leccion) bool {
	anterior := ""
	for _, l := range lecciones {
		if l.HashAnterior != anterior {
			return false
		}
		base := Leccion{Titulo: l.Titulo, Componente: l.Componente,
			Evidencia: l.Evidencia, Veredicto: l.Veredicto,
			HashAnterior: l.HashAnterior}
		datos, _ := json.Marshal(base)
		suma := sha256.Sum256(datos)
		if hex.EncodeToString(suma[:]) != l.Hash {
			return false
		}
		anterior = l.Hash
	}
	return true
}
