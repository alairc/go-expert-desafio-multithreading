package cep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	FonteBrasilAPI = "BrasilAPI"
	FonteViaCEP    = "ViaCEP"

	urlBrasilAPI = "https://brasilapi.com.br/api/cep/v1/%s"
	urlViaCEP    = "http://viacep.com.br/ws/%s/json/"
)

// Buscador dispara as consultas às duas APIs em paralelo.
// As URLs são campos para permitir a substituição por servidores fake nos testes.
type Buscador struct {
	HTTPClient   *http.Client
	URLBrasilAPI string // template com um %s para o CEP
	URLViaCEP    string // template com um %s para o CEP
}

// NovoBuscador devolve um Buscador apontando para as APIs reais.
func NovoBuscador() *Buscador {
	return &Buscador{
		HTTPClient:   &http.Client{Timeout: 10 * time.Second},
		URLBrasilAPI: urlBrasilAPI,
		URLViaCEP:    urlViaCEP,
	}
}

// resultado é o que cada goroutine devolve pelo canal.
type resultado struct {
	endereco *Endereco
	err      error
}

// Buscar consulta as duas APIs simultaneamente e devolve o primeiro endereço
// recebido, descartando a resposta mais lenta. Se o contexto expirar antes de
// qualquer resposta válida, o erro devolvido embrulha context.DeadlineExceeded.
func (b *Buscador) Buscar(ctx context.Context, cep string) (*Endereco, error) {
	// Buffer 2: a goroutine perdedora nunca fica bloqueada escrevendo no canal.
	ch := make(chan resultado, 2)

	go func() {
		endereco, err := b.buscarBrasilAPI(ctx, cep)
		ch <- resultado{endereco, err}
	}()
	go func() {
		endereco, err := b.buscarViaCEP(ctx, cep)
		ch <- resultado{endereco, err}
	}()

	// Uma API pode falhar rápido (404, JSON inválido, rede); nesse caso ainda
	// vale esperar a outra até o prazo do contexto acabar.
	var falhas []error
	for i := 0; i < 2; i++ {
		select {
		case r := <-ch:
			if r.err == nil {
				return r.endereco, nil
			}
			falhas = append(falhas, r.err)
		case <-ctx.Done():
			return nil, fmt.Errorf("nenhuma API respondeu a tempo: %w", ctx.Err())
		}
	}

	if ctx.Err() != nil {
		return nil, fmt.Errorf("nenhuma API respondeu a tempo: %w", ctx.Err())
	}
	return nil, fmt.Errorf("as duas APIs falharam: %w", errors.Join(falhas...))
}

// respostaBrasilAPI mapeia o JSON de https://brasilapi.com.br/api/cep/v1/{cep}
type respostaBrasilAPI struct {
	CEP          string `json:"cep"`
	State        string `json:"state"`
	City         string `json:"city"`
	Neighborhood string `json:"neighborhood"`
	Street       string `json:"street"`
}

func (b *Buscador) buscarBrasilAPI(ctx context.Context, cep string) (*Endereco, error) {
	corpo, err := b.get(ctx, fmt.Sprintf(b.URLBrasilAPI, cep))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", FonteBrasilAPI, err)
	}

	var r respostaBrasilAPI
	if err := json.Unmarshal(corpo, &r); err != nil {
		return nil, fmt.Errorf("%s: resposta inválida: %w", FonteBrasilAPI, err)
	}

	return &Endereco{
		Fonte:      FonteBrasilAPI,
		CEP:        r.CEP,
		Logradouro: r.Street,
		Bairro:     r.Neighborhood,
		Cidade:     r.City,
		Estado:     r.State,
	}, nil
}

// respostaViaCEP mapeia o JSON de http://viacep.com.br/ws/{cep}/json/
type respostaViaCEP struct {
	CEP        string `json:"cep"`
	Logradouro string `json:"logradouro"`
	Bairro     string `json:"bairro"`
	Localidade string `json:"localidade"`
	UF         string `json:"uf"`
	// O ViaCEP responde 200 com {"erro": true} (ou "true") para CEP inexistente.
	Erro any `json:"erro"`
}

func (b *Buscador) buscarViaCEP(ctx context.Context, cep string) (*Endereco, error) {
	corpo, err := b.get(ctx, fmt.Sprintf(b.URLViaCEP, cep))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", FonteViaCEP, err)
	}

	var r respostaViaCEP
	if err := json.Unmarshal(corpo, &r); err != nil {
		return nil, fmt.Errorf("%s: resposta inválida: %w", FonteViaCEP, err)
	}
	if r.Erro != nil {
		return nil, fmt.Errorf("%s: CEP %s não encontrado", FonteViaCEP, cep)
	}

	return &Endereco{
		Fonte:      FonteViaCEP,
		CEP:        r.CEP,
		Logradouro: r.Logradouro,
		Bairro:     r.Bairro,
		Cidade:     r.Localidade,
		Estado:     r.UF,
	}, nil
}

func (b *Buscador) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := b.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status inesperado: %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}
