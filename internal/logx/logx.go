// Package logx grava um registro de cada execução em
// %LOCALAPPDATA%\jdkm\logs, um arquivo por dia, apagando os de mais de 30
// dias. Não grava senhas nem dados pessoais: a pasta do usuário vira
// %USERPROFILE%.
package logx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// KeepDays é quantos dias de log ficam guardados.
const KeepDays = 30

// Logger escreve no arquivo e, com --verbose, também na tela.
type Logger struct {
	f       *os.File
	verbose io.Writer
	redact  func(string) string
}

// Open abre o log do dia. Falhas são ignoradas: o log nunca impede o app de
// funcionar.
func Open(dir string, verbose io.Writer, redact func(string) string) *Logger {
	l := &Logger{verbose: verbose, redact: redact}
	if dir == "" {
		return l
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return l
	}
	cleanup(dir, time.Now())
	name := filepath.Join(dir, "jdkm-"+time.Now().Format("2006-01-02")+".log")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		l.f = f
	}
	return l
}

func cleanup(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	limit := now.AddDate(0, 0, -KeepDays)
	for _, e := range entries {
		n := e.Name()
		if !e.Type().IsRegular() || !strings.HasPrefix(n, "jdkm-") || !strings.HasSuffix(n, ".log") {
			continue
		}
		d, err := time.Parse("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(n, "jdkm-"), ".log"))
		if err == nil && d.Before(limit) {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
}

// Printf grava uma linha com data e hora.
func (l *Logger) Printf(format string, a ...any) {
	if l == nil {
		return
	}
	msg := fmt.Sprintf(format, a...)
	if l.redact != nil {
		msg = l.redact(msg)
	}
	line := time.Now().Format("2006-01-02 15:04:05") + " " + msg + "\n"
	if l.f != nil {
		_, _ = l.f.WriteString(line)
	}
	if l.verbose != nil {
		fmt.Fprint(l.verbose, " [log] "+msg+"\n")
	}
}

// Close fecha o arquivo.
func (l *Logger) Close() {
	if l != nil && l.f != nil {
		l.f.Close()
		l.f = nil
	}
}
