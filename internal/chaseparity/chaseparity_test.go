package chaseparity

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSwarmPlanParallelRolesAndHeld(t *testing.T) {
	out, err := SwarmPlan([]string{"revisa el costo", "busca el riesgo", "borra el archivo viejo"}, 16)
	if err != nil {
		t.Fatal(err)
	}
	if out["workers"] != 8 {
		t.Fatalf("workers=%v", out["workers"])
	}
	held := out["held_for_owner"].([]string)
	if len(held) != 1 {
		t.Fatalf("held=%v", held)
	}
	batches := out["batches"].([]map[string]any)
	if batches[0]["mode"] != "paralelo" {
		t.Fatalf("mode=%v", batches[0]["mode"])
	}
}

func TestSwarmPlanSerialOnDependency(t *testing.T) {
	out, err := SwarmPlan([]string{"descarga el informe", "luego resumelo con eso"}, 4)
	if err != nil {
		t.Fatal(err)
	}
	batches := out["batches"].([]map[string]any)
	if !strings.Contains(batches[0]["mode"].(string), "serie") {
		t.Fatalf("mode=%v", batches[0]["mode"])
	}
}

func TestFilitaPlanAckAndOverflow(t *testing.T) {
	out, err := FilitaPlan([]string{"una", "otra"}, "modelo local")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out["ack"].(string), "modelo local") {
		t.Fatalf("ack=%v", out["ack"])
	}
	many := make([]string, 25)
	for i := range many {
		many[i] = "tarea"
	}
	out, err = FilitaPlan(many, "")
	if err != nil {
		t.Fatal(err)
	}
	if out["accepted"] != false {
		t.Fatalf("accepted=%v", out["accepted"])
	}
}

func TestLocalModelAdviceByRAM(t *testing.T) {
	out, _ := LocalModelAdvice(1)
	if !strings.Contains(out["recommended"].(string), "ninguno") {
		t.Fatalf("%v", out)
	}
	out, _ = LocalModelAdvice(2)
	if out["recommended"] != "Qwen2.5 0.5B" {
		t.Fatalf("%v", out)
	}
	out, _ = LocalModelAdvice(15.6)
	if !strings.Contains(out["recommended"].(string), "1.5B") {
		t.Fatalf("%v", out)
	}
	if _, err := LocalModelAdvice(0); err == nil {
		t.Fatal("expected error")
	}
}

func TestAuxiliariesElevenClasses(t *testing.T) {
	out := Auxiliaries()
	if len(out["classes"].([]map[string]any)) != 11 {
		t.Fatalf("classes=%v", out["classes"])
	}
}

func TestReasoningFormatRedactsSecrets(t *testing.T) {
	out, err := ReasoningFormat("pienso usar token=abc123secreto y sk-1234567890abcdef")
	if err != nil {
		t.Fatal(err)
	}
	block := out["block"].(string)
	if strings.Contains(block, "abc123secreto") || strings.Contains(block, "sk-1234") {
		t.Fatalf("secret leaked: %s", block)
	}
	if !strings.HasPrefix(block, "🧠 Pensamientos") {
		t.Fatalf("block=%s", block)
	}
}

func chainLine(t *testing.T, prev string, body map[string]any) string {
	t.Helper()
	body["prev"] = prev
	h, err := ChainHash(prev, body)
	if err != nil {
		t.Fatal(err)
	}
	body["hash"] = h
	b, _ := json.Marshal(body)
	return string(b)
}

func TestChainlogVerifyOkAndTamper(t *testing.T) {
	l1 := chainLine(t, "", map[string]any{"n": 1.0, "what": "mision creada"})
	var first map[string]any
	_ = json.Unmarshal([]byte(l1), &first)
	l2 := chainLine(t, first["hash"].(string), map[string]any{"n": 2.0, "what": "mision completada"})
	out, err := ChainlogVerify([]string{l1, l2})
	if err != nil || out["ok"] != true || out["merkle_root"] == "" {
		t.Fatalf("out=%v err=%v", out, err)
	}
	// Tampered body must fail.
	bad := strings.Replace(l2, "completada", "editada", 1)
	out, _ = ChainlogVerify([]string{l1, bad})
	if out["ok"] != false {
		t.Fatalf("tamper not detected: %v", out)
	}
	// Deleted first entry must fail linkage.
	out, _ = ChainlogVerify([]string{l2})
	if out["ok"] != false {
		t.Fatalf("deletion not detected: %v", out)
	}
}

func TestCapabilitiesNeverList(t *testing.T) {
	out := Capabilities()
	if len(out["never"].([]string)) == 0 || len(out["parity"].([]map[string]any)) < 8 {
		t.Fatalf("%v", out)
	}
}

func TestLocalTools60Catalog(t *testing.T) {
	out := LocalTools60()
	if out["total"] != 60 || len(out["families"].([]map[string]any)) != 12 {
		t.Fatalf("%v", out["total"])
	}
}
func TestParityV013Maps(t *testing.T) {
	if len(SmartQueue()["order"].([]string)) != 6 {
		t.Fatal("smart queue")
	}
	if OfflinePlan()["respect_no"] != true {
		t.Fatal("offline")
	}
	if len(Bacteriano()["flows"].([]map[string]any)) != 4 {
		t.Fatal("bacteriano")
	}
	if len(NeverReturn()["cases"].([]map[string]any)) != 3 {
		t.Fatal("never return")
	}
	if Freedom()["daily_cap_tokens"] != 50000 {
		t.Fatal("freedom cap")
	}
	caps := Capabilities()
	if caps["chase_version"] != "0.37.0" || caps["chase_commit"] != "5364cf09923323513607212e1b3331ac2e6c2a8a" || caps["companion_version"] != "0.14.0" || caps["gembridge_version"] != "0.12.3" {
		t.Fatalf("%v", caps)
	}
}

func TestTanda2Parity037(t *testing.T) {
	out, err := Tanda2("finca", "uno\ndos", "uno\ntres", "#000000", "#ffffff", 100, 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	if out["chase_version"] != "0.37.0" || out["perfil"] != "finca" {
		t.Fatalf("%v", out)
	}
	if out["chase_commit"] != "5364cf09923323513607212e1b3331ac2e6c2a8a" {
		t.Fatalf("commit=%v", out["chase_commit"])
	}
	fert := out["fertilizante"].(map[string]any)
	if fert["total_kg"] != 200.0 {
		t.Fatalf("fert=%v", fert)
	}
	con := out["contraste"].(map[string]any)
	if ratio := con["ratio"].(float64); ratio < 20.9 || ratio > 21.1 || con["pasa_aa_texto_normal"] != true {
		t.Fatalf("contraste=%v", con)
	}
	modo := out["modo"].(map[string]any)
	if modo["nombre"] != "ligero" || modo["contexto_tokens"] != 8000 {
		t.Fatalf("modo=%v", modo)
	}
	diff := out["diff"].([]string)
	if len(diff) != 3 || diff[0] != " uno" || diff[1] != "-dos" || diff[2] != "+tres" {
		t.Fatalf("diff=%v", diff)
	}
	if _, err := Tanda2("secreto", "", "", "", "", 0, 0, 8); err == nil {
		t.Fatal("perfil invalido debio fallar")
	}
	if _, err := Tanda2("", "", "", "#000", "#ffffff", 0, 0, 8); err == nil {
		t.Fatal("color invalido debio fallar")
	}
	if _, err := Tanda2("", "", "", "", "", 100, 0, 8); err == nil {
		t.Fatal("area invalida debio fallar")
	}
}
