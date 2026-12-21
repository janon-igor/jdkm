// Package ui escreve no CMD no padrão visual do plano: cabeçalho, listas
// numeradas e mensagens [OK], [!] e [ERRO].
package ui

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Separator é a linha que fecha o cabeçalho (cabe em 80 colunas).
const Separator = " ------------------------------------------------------------"

const (
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	red    = "\x1b[31m"
	reset  = "\x1b[0m"
)

// UI é a saída e a entrada do terminal.
type UI struct {
	Out   io.Writer
	In    *bufio.Reader
	Color bool
}

// New cria a UI.
func New(out io.Writer, in io.Reader, color bool) *UI {
	return &UI{Out: out, In: bufio.NewReader(in), Color: color}
}

func (u *UI) paint(c, s string) string {
	if !u.Color {
		return s
	}
	return c + s + reset
}

// Printf escreve texto livre.
func (u *UI) Printf(format string, a ...any) { fmt.Fprintf(u.Out, format, a...) }

// Println escreve uma linha.
func (u *UI) Println(a ...any) { fmt.Fprintln(u.Out, a...) }

// OK escreve " [OK] msg" e linhas de detalhe alinhadas.
func (u *UI) OK(msg string, details ...string) { u.tagged(green, "[OK]", msg, details) }

// Warn escreve " [!] msg".
func (u *UI) Warn(msg string, details ...string) { u.tagged(yellow, "[!]", msg, details) }

// Error escreve " [ERRO] msg" com o próximo passo na linha de baixo.
func (u *UI) Error(msg string, details ...string) { u.tagged(red, "[ERRO]", msg, details) }

func (u *UI) tagged(color, tag, msg string, details []string) {
	fmt.Fprintf(u.Out, " %s %s\n", u.paint(color, tag), msg)
	pad := strings.Repeat(" ", len(tag)+2)
	for _, d := range details {
		fmt.Fprintf(u.Out, "%s%s\n", pad, d)
	}
}

// Ask mostra a pergunta e lê uma linha. ok é false em fim de entrada.
func (u *UI) Ask(prompt string) (answer string, ok bool) {
	fmt.Fprint(u.Out, prompt)
	line, err := u.In.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(u.Out)
		return "", false
	}
	return strings.TrimSpace(line), true
}

// Confirm pergunta [s/N]. Só "s", "sim", "y" ou "yes" confirmam.
func (u *UI) Confirm(prompt string) bool {
	a, ok := u.Ask(prompt + " [s/N]: ")
	if !ok {
		return false
	}
	switch strings.ToLower(a) {
	case "s", "sim", "y", "yes":
		return true
	}
	return false
}

// Bar desenha a barra de progresso numa linha só.
func (u *UI) Bar(label string, done, total int64) {
	const width = 32
	pct := 0
	if total > 0 {
		pct = int(done * 100 / total)
		if pct > 100 {
			pct = 100
		}
	}
	filled := pct * width / 100
	bar := strings.Repeat("#", filled) + strings.Repeat(".", width-filled)
	if total > 0 {
		fmt.Fprintf(u.Out, "\r %-11s [%s] %3d%%", label, bar, pct)
	} else {
		fmt.Fprintf(u.Out, "\r %-11s %s", label, HumanBytes(done))
	}
}

// HumanBytes mostra o tamanho em KB, MB ou GB.
func HumanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return strings.Replace(fmt.Sprintf("%.1f GB", float64(n)/(1<<30)), ".", ",", 1)
	case n >= 1<<20:
		return fmt.Sprintf("%d MB", n>>20)
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// Dots completa a linha com pontos até a coluna 48, no estilo do plano.
func Dots(label string) string {
	const col = 48
	if len([]rune(label)) >= col {
		return label + " "
	}
	return label + " " + strings.Repeat(".", col-len([]rune(label))-1) + " "
}
