// Package evidence provides SHA-256 receipts for mission evidence, so a
// delivery can be checked later against the exact bytes that were claimed.
package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// Receipt is the verifiable fingerprint of one evidence artifact.
type Receipt struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// ForBytes hashes an in-memory artifact.
func ForBytes(name string, data []byte) Receipt {
	sum := sha256.Sum256(data)
	return Receipt{Path: name, Bytes: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

// ForFile hashes a file without loading it fully into memory.
func ForFile(path string) (Receipt, error) {
	f, err := os.Open(path)
	if err != nil {
		return Receipt{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return Receipt{}, fmt.Errorf("hash %s: %w", path, err)
	}
	return Receipt{Path: path, Bytes: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// Verify reports whether data still matches the receipt.
func (r Receipt) Verify(data []byte) bool {
	return ForBytes(r.Path, data).SHA256 == r.SHA256
}
