package cep

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	jsonBrasilAPI = `{"cep":"01153000","state":"SP","city":"São Paulo","neighborhood":"Barra Funda","street":"Rua Vitorino Carmilo"}`
	jsonViaCEP    = `{"cep":"01153-000","logradouro":"Rua Vitorino Carmilo","bairro":"Barra Funda","localidade":"São Paulo","uf":"SP"}`
)

// servidorFake responde com o corpo informado após um atraso.
func servidorFake(t *testing.T, atraso time.Duration, status int, corpo string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(atraso):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(corpo))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/%s"
}

func buscadorDeTeste(urlBrasil, urlVia string) *Buscador {
	return &Buscador{HTTPClient: http.DefaultClient, URLBrasilAPI: urlBrasil, URLViaCEP: urlVia}
}

func TestBuscarVenceBrasilAPI(t *testing.T) {
	b := buscadorDeTeste(
		servidorFake(t, 10*time.Millisecond, http.StatusOK, jsonBrasilAPI),
		servidorFake(t, 300*time.Millisecond, http.StatusOK, jsonViaCEP),
	)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	endereco, err := b.Buscar(ctx, "01153000")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if endereco.Fonte != FonteBrasilAPI {
		t.Errorf("fonte = %q, esperado %q", endereco.Fonte, FonteBrasilAPI)
	}
	if endereco.Logradouro != "Rua Vitorino Carmilo" || endereco.Estado != "SP" {
		t.Errorf("endereço mal mapeado: %+v", endereco)
	}
}

func TestBuscarVenceViaCEP(t *testing.T) {
	b := buscadorDeTeste(
		servidorFake(t, 300*time.Millisecond, http.StatusOK, jsonBrasilAPI),
		servidorFake(t, 10*time.Millisecond, http.StatusOK, jsonViaCEP),
	)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	endereco, err := b.Buscar(ctx, "01153000")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if endereco.Fonte != FonteViaCEP {
		t.Errorf("fonte = %q, esperado %q", endereco.Fonte, FonteViaCEP)
	}
	if endereco.Cidade != "São Paulo" {
		t.Errorf("endereço mal mapeado: %+v", endereco)
	}
}

func TestBuscarTimeout(t *testing.T) {
	b := buscadorDeTeste(
		servidorFake(t, 2*time.Second, http.StatusOK, jsonBrasilAPI),
		servidorFake(t, 2*time.Second, http.StatusOK, jsonViaCEP),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	if _, err := b.Buscar(ctx, "01153000"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("erro = %v, esperado context.DeadlineExceeded", err)
	}
}

// Uma API falhando rápido não pode "vencer a corrida": a outra ainda deve ser aguardada.
func TestBuscarUmaAPIFalha(t *testing.T) {
	b := buscadorDeTeste(
		servidorFake(t, 0, http.StatusNotFound, `{"message":"CEP não encontrado"}`),
		servidorFake(t, 50*time.Millisecond, http.StatusOK, jsonViaCEP),
	)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	endereco, err := b.Buscar(ctx, "01153000")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if endereco.Fonte != FonteViaCEP {
		t.Errorf("fonte = %q, esperado %q", endereco.Fonte, FonteViaCEP)
	}
}

func TestBuscarAmbasFalham(t *testing.T) {
	b := buscadorDeTeste(
		servidorFake(t, 0, http.StatusNotFound, `{"message":"CEP não encontrado"}`),
		servidorFake(t, 0, http.StatusOK, `{"erro":"true"}`), // ViaCEP: 200 com erro no corpo
	)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	_, err := b.Buscar(ctx, "00000000")
	if err == nil {
		t.Fatal("esperado erro, obtido nil")
	}
	if !strings.Contains(err.Error(), FonteBrasilAPI) || !strings.Contains(err.Error(), FonteViaCEP) {
		t.Errorf("erro deveria citar as duas APIs, obtido: %v", err)
	}
}

func TestNormalizar(t *testing.T) {
	casos := []struct {
		entrada  string
		esperado string
		erro     bool
	}{
		{"01153000", "01153000", false},
		{"01153-000", "01153000", false},
		{" 01153-000 ", "01153000", false},
		{"1153000", "", true},
		{"abcdefgh", "", true},
		{"", "", true},
	}

	for _, c := range casos {
		obtido, err := Normalizar(c.entrada)
		if c.erro {
			if err == nil {
				t.Errorf("Normalizar(%q): esperado erro", c.entrada)
			}
			continue
		}
		if err != nil {
			t.Errorf("Normalizar(%q): erro inesperado: %v", c.entrada, err)
		}
		if obtido != c.esperado {
			t.Errorf("Normalizar(%q) = %q, esperado %q", c.entrada, obtido, c.esperado)
		}
	}
}
