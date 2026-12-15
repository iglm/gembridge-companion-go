package chaseencargos

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func seed(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	id := "ENC-20261215-173400-prueba-viva"
	body := "---\nid: " + id + "\ntitulo: Prueba viva\ncreado: 2026-12-15T22:34:00Z\n---\n\n# Encargo\n\nHaz la prueba.\n"
	if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Store{Dir: dir}, id
}

func TestLiveWireClaimHeartbeatDeliver(t *testing.T) {
	s, id := seed(t)
	tasks, err := s.List(true, 10)
	if err != nil || len(tasks) != 1 || tasks[0].State != "pendiente" {
		t.Fatalf("list pending: %+v %v", tasks, err)
	}
	claimed, err := s.Claim(id, "gemini")
	if err != nil || claimed.State != "reclamada" || !strings.Contains(claimed.Body, "Haz la prueba") || !strings.Contains(claimed.Contrato, "chase-gembridge-v1") {
		t.Fatalf("claim: %+v %v", claimed, err)
	}
	if _, err := s.Claim(id, "otro"); err == nil {
		t.Fatal("live lease must never be stolen")
	}
	if _, err := s.Heartbeat(id, "otro"); err == nil {
		t.Fatal("only holder heartbeats")
	}
	if _, err := s.Heartbeat(id, "gemini"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Deliver(id, "gemini", "corto"); err == nil {
		t.Fatal("short delivery must fail")
	}
	result := "# Resultado\n\nQué se hizo: la prueba completa del cableado.\n\n## Evidencia\n\n- comando go test ./... verde, conteo 1/1, ruta encargos/" + id + ".resultado.md\narchivos_tocados: ninguno\n"
	done, err := s.Deliver(id, "gemini", result)
	if err != nil || done.State != "entregada" {
		t.Fatalf("deliver: %+v %v", done, err)
	}
}

func TestExpiredLeaseReclaimAndTraversal(t *testing.T) {
	s, id := seed(t)
	past := time.Now().UTC().Add(-time.Hour)
	s.Now = func() time.Time { return past }
	if _, err := s.Claim(id, "gemini"); err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return past.Add(2 * time.Hour) } // lease expired
	claimed, err := s.Claim(id, "gemini-2")
	if err != nil || claimed.Worker != "gemini-2" {
		t.Fatalf("reclaim expired: %+v %v", claimed, err)
	}
	if _, err := s.Status("../fuera"); err == nil {
		t.Fatal("path traversal must fail")
	}
	if _, err := s.Deliver(id, "gemini", strings.Repeat("evidencia ", 30)); err == nil {
		t.Fatal("non-holder must not deliver")
	}
}

func TestDeliverRejectsSecretAndBadHash(t *testing.T) {
	s, id := seed(t)
	if _, err := s.Claim(id, "gemini"); err != nil {
		t.Fatal(err)
	}
	secret := "ghp_" + strings.Repeat("b", 24)
	bad := "# Resultado\n\n## Evidencia\n\narchivos_tocados: ninguno\n- token: " + secret + "\n" + strings.Repeat("detalle. ", 20)
	if _, err := s.Deliver(id, "gemini", bad); err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("secret delivery must fail without echo: %v", err)
	}
	noHash := "# Resultado\n\n## Evidencia\n\n- comando corrido, créeme.\n" + strings.Repeat("detalle. ", 20)
	if _, err := s.Deliver(id, "gemini", noHash); err == nil {
		t.Fatal("evidence without hashes or archivos_tocados must fail")
	}
}
