package ppc

import "testing"

func propuesta(t *testing.T, componente, tamano string) *Propuesta {
	t.Helper()
	p, err := Proponer("P-1", "forma nueva", componente, "productor",
		"baja errores", "errores", 5, tamano, false)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestChecklist8YProtegidos(t *testing.T) {
	items := Checklist()
	if len(items) != 8 {
		t.Fatalf("items=%d", len(items))
	}
	protegidos := 0
	for _, i := range items {
		if i.Protegido {
			protegidos++
		}
	}
	if protegidos != 2 {
		t.Fatalf("protegidos=%d", protegidos)
	}
}

func TestPresupuestoYSondaSinEvidencia(t *testing.T) {
	p := propuesta(t, "scripts", "S")
	if err := p.Probar(3, "  "); err == nil {
		t.Fatal("sonda sin evidencia debio fallar")
	}
	if err := p.Probar(3, "conteo 3 vs 5"); err != nil {
		t.Fatal(err)
	}
	if err := p.Probar(2, "otra"); err == nil {
		t.Fatal("presupuesto S=1 debio agotarse")
	}
}

func TestComponerExigeMejoraYVerificadorDistinto(t *testing.T) {
	p := propuesta(t, "scripts", "M")
	if err := p.Componer("verificador", false); err == nil {
		t.Fatal("componer sin sonda debio fallar")
	}
	_ = p.Probar(7, "peor: 7 errores")
	if err := p.Componer("verificador", false); err == nil {
		t.Fatal("componer sin mejora debio fallar")
	}
	_ = p.Probar(3, "mejor: 3 errores")
	if err := p.Componer("productor", false); err == nil {
		t.Fatal("mismo proponente y verificador debio fallar")
	}
	if err := p.Componer("verificador", false); err != nil {
		t.Fatal(err)
	}
	if p.Estado != "compuesta" {
		t.Fatalf("estado=%s", p.Estado)
	}
}

func TestGuardarrailesNuncaAutoeditables(t *testing.T) {
	p := propuesta(t, "guardarrailes", "M")
	_ = p.Probar(3, "sonda ganadora con evidencia")
	if err := p.Componer("verificador", false); err == nil {
		t.Fatal("guardarrailes sin aprobacion explicita debio fallar")
	}
	if err := p.Componer("verificador", true); err != nil {
		t.Fatal(err)
	}
}

func TestRegistroLeccionesCadena(t *testing.T) {
	l1, err := NuevaLeccion("l1", "scripts", "test 6/6", "compuesta", "")
	if err != nil {
		t.Fatal(err)
	}
	l2, err := NuevaLeccion("l2", "memoria", "hash abc", "descartada", l1.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if !VerificarCadena([]Leccion{l1, l2}) {
		t.Fatal("cadena valida debio verificar")
	}
	l2.Evidencia = "editada"
	if VerificarCadena([]Leccion{l1, l2}) {
		t.Fatal("cadena editada no debio verificar")
	}
	if _, err := NuevaLeccion("x", "scripts", "", "compuesta", ""); err == nil {
		t.Fatal("leccion sin evidencia debio fallar")
	}
}
