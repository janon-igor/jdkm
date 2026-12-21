// Package javaexec roda "java -version" por caminho completo.
package javaexec

import (
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var reVersion = regexp.MustCompile(`version "([^"]+)"`)

// Version roda <jdk>\bin\java.exe -version e devolve a primeira linha e a
// versão entre aspas. Nunca procura o java pelo PATH.
func Version(jdkDir string) (line, version string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	exe := filepath.Join(jdkDir, "bin", "java.exe")
	cmd := exec.CommandContext(ctx, exe, "-version")
	cmd.Dir = filepath.Join(jdkDir, "bin")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", "", err
	}
	text := strings.TrimSpace(string(out))
	line, _, _ = strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	if m := reVersion.FindStringSubmatch(text); m != nil {
		version = m[1]
	}
	return line, version, nil
}
