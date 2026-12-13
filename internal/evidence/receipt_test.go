package evidence

import "testing"

func TestReceiptVerify(t *testing.T) {
	r := ForBytes("demo.txt", []byte("hola"))
	if r.Bytes != 4 || len(r.SHA256) != 64 {
		t.Fatalf("unexpected receipt: %+v", r)
	}
	if !r.Verify([]byte("hola")) {
		t.Fatal("receipt should verify identical bytes")
	}
	if r.Verify([]byte("chao")) {
		t.Fatal("receipt must not verify different bytes")
	}
}
