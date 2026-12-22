//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// sinais que cancelam o comando em andamento: Ctrl+C, terminal fechado e
// pedido de encerramento.
var sinais = []os.Signal{os.Interrupt, syscall.SIGTERM}

func init() {
	// Com nohup, fechar o terminal não deve parar o jdkm.
	if !signal.Ignored(syscall.SIGHUP) {
		sinais = append(sinais, syscall.SIGHUP)
	}
}
