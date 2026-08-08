// Package cep consulta um CEP em duas APIs distintas simultaneamente
// (BrasilAPI e ViaCEP) e devolve a resposta que chegar primeiro.
package cep

import (
	"fmt"
	"regexp"
	"strings"
)

// Endereco é o formato unificado das respostas das duas APIs.
type Endereco struct {
	Fonte      string // "BrasilAPI" ou "ViaCEP"
	CEP        string
	Logradouro string
	Bairro     string
	Cidade     string
	Estado     string
}

func (e Endereco) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "API:        %s\n", e.Fonte)
	fmt.Fprintf(&b, "CEP:        %s\n", e.CEP)
	fmt.Fprintf(&b, "Logradouro: %s\n", e.Logradouro)
	fmt.Fprintf(&b, "Bairro:     %s\n", e.Bairro)
	fmt.Fprintf(&b, "Cidade:     %s\n", e.Cidade)
	fmt.Fprintf(&b, "Estado:     %s", e.Estado)
	return b.String()
}

var naoDigitos = regexp.MustCompile(`\D`)

// Normalizar remove a máscara do CEP e garante que ele tenha 8 dígitos.
func Normalizar(cep string) (string, error) {
	limpo := naoDigitos.ReplaceAllString(strings.TrimSpace(cep), "")
	if len(limpo) != 8 {
		return "", fmt.Errorf("CEP inválido: %q (informe 8 dígitos, ex.: 01153000 ou 01153-000)", cep)
	}
	return limpo, nil
}
