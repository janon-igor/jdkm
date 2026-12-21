package installer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"jdkm/internal/layout"
)

// Marker é o conteúdo do arquivo .jdkm dentro de cada JDK instalada.
type Marker struct {
	InstalledBy string    `json:"installed_by"`
	InstalledAt time.Time `json:"installed_at"`
	Release     string    `json:"release"`
	SHA256      string    `json:"sha256"`
}

// WriteMarker grava o marcador .jdkm.
func WriteMarker(jdkDir, release, sha string) error {
	m := Marker{InstalledBy: "jdkm", InstalledAt: time.Now().UTC(), Release: release, SHA256: sha}
	b, _ := json.MarshalIndent(m, "", "  ")
	path := filepath.Join(jdkDir, layout.MarkerFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ReadMarker lê e confere o marcador.
func ReadMarker(jdkDir string) (*Marker, error) {
	path := filepath.Join(jdkDir, layout.MarkerFile)
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 64<<10 {
		return nil, fmt.Errorf("marcador inválido")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Marker
	if err := json.Unmarshal(b, &m); err != nil || m.InstalledBy != "jdkm" {
		return nil, fmt.Errorf("marcador inválido")
	}
	return &m, nil
}
