package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/alairc/go-expert-desafio-multithreading/internal/cep"
)

const cepPadrao = "01153000"

func main() {
	timeout := flag.Duration("timeout", time.Second, "tempo limite total para as duas APIs responderem")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Uso: %s [flags] [cep]\n\nFlags:\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	entrada := cepPadrao
	if flag.NArg() > 0 {
		entrada = flag.Arg(0)
	}

	codigo, err := cep.Normalizar(entrada)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	inicio := time.Now()
	endereco, err := cep.NovoBuscador().Buscar(ctx, codigo)
	decorrido := time.Since(inicio)

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintf(os.Stderr, "erro: timeout — nenhuma API respondeu em %s\n", *timeout)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}

	fmt.Println(endereco)
	fmt.Printf("Tempo:      %s\n", decorrido.Round(time.Millisecond))
}
