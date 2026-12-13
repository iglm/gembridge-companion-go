package ecosystem

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Persistent anti-noise: the filter state survives restarts, so a
// service bounce does not re-announce every known fact. State is a
// small JSON file written atomically (temp + fsync + rename), 0600.

type noiseState struct {
	Seen map[string]seenAlertJSON `json:"seen"`
}

type seenAlertJSON struct {
	Hash string    `json:"hash"`
	At   time.Time `json:"at"`
}

// Save persists the seen-alert state to path atomically.
func (f *NoiseFilter) Save(path string) error {
	st := noiseState{Seen: make(map[string]seenAlertJSON, len(f.seen))}
	for k, v := range f.seen {
		st.Seen[k] = seenAlertJSON{Hash: v.hash, At: v.at}
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".noise-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// LoadNoiseFilter restores a filter from path. A missing file yields
// a fresh filter (first run); a corrupt file is an error, never a
// silent reset that would re-announce everything.
func LoadNoiseFilter(path string, window time.Duration, quietStart, quietEnd int) (*NoiseFilter, error) {
	f := NewNoiseFilter(window, quietStart, quietEnd)
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	var st noiseState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	for k, v := range st.Seen {
		f.seen[k] = seenAlert{hash: v.Hash, at: v.At}
	}
	return f, nil
}
