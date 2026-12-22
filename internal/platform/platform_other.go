//go:build !windows && !linux

package platform

import (
	"os"
	"path/filepath"
)

// New devolve, no macOS e em outros sistemas sem suporte, a plataforma
// simulada, com raiz em JDKM_DEV_ROOT ou em ~/.jdkm-dev.
func New() Platform {
	root := os.Getenv("JDKM_DEV_ROOT")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".jdkm-dev")
	}
	return NewDev(root)
}
