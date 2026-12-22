// Command jdkm é o gerenciador de versões do Java JDK para Windows e Linux.
package main

import (
	"context"
	"os"
	"os/signal"

	"jdkm/internal/app"
	"jdkm/internal/platform"
)

func main() {
	p := platform.New()
	opt := app.DefaultOptions(p)
	opt.Color = p.SetupConsole()

	// Ctrl+C (e, no Linux, fechar o terminal) cancela pelo contexto; cada comando decide como parar limpo.
	ctx, stop := signal.NotifyContext(context.Background(), sinais...)
	code := app.Run(ctx, opt, os.Args[1:])
	stop()
	os.Exit(code)
}
