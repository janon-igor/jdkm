package main

import "os"

// sinais que cancelam o comando em andamento.
var sinais = []os.Signal{os.Interrupt}
