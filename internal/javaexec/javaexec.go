// Package javaexec roda "java -version" por caminho completo.
package javaexec

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var reVersion = regexp.MustCompile(`version "([^"]+)"`)

// Version roda <jdk>/bin/<javaExe> -version e devolve a linha da versão e a
// versão entre aspas. Nunca procura o java pelo PATH.
func Version(jdkDir, javaExe string) (line, version string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	exe := filepath.Join(jdkDir, "bin", javaExe)
	cmd := exec.CommandContext(ctx, exe, "-version")
	cmd.Dir = filepath.Join(jdkDir, "bin")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if first, _ := parse(string(out)); first != "" {
			return "", "", fmt.Errorf("%w: %s", err, first)
		}
		return "", "", err
	}
	line, version = parse(string(out))
	return line, version, nil
}

// parse acha a linha da versão. Ela nem sempre é a primeira: com a variável
// JAVA_TOOL_OPTIONS, por exemplo, o Java escreve um aviso antes.
func parse(out string) (line, version string) {
	text := strings.TrimSpace(out)
	for _, l := range strings.Split(text, "\n") {
		if m := reVersion.FindStringSubmatch(l); m != nil {
			return strings.TrimSpace(l), m[1]
		}
	}
	line, _, _ = strings.Cut(text, "\n")
	return strings.TrimSpace(line), ""
}
