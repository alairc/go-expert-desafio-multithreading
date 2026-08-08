# Desafio Go Expert — Multithreading

CLI em Go que consulta um CEP em **duas APIs ao mesmo tempo** e exibe a resposta da que chegar primeiro, descartando a mais lenta. O tempo limite total é de **1 segundo**.

APIs consultadas:

| API | Endpoint |
|---|---|
| BrasilAPI | `https://brasilapi.com.br/api/cep/v1/{cep}` |
| ViaCEP | `http://viacep.com.br/ws/{cep}/json/` |

## Como funciona

- Cada API é consultada em sua própria **goroutine**; ambas as requisições saem simultaneamente.
- As goroutines escrevem em um **channel** com buffer 2, então a perdedora nunca fica bloqueada — sua resposta é simplesmente descartada.
- Um **`select`** no `main` da busca aguarda o channel e o `ctx.Done()` (timeout de 1s, via `context.WithTimeout`) — o que ocorrer primeiro vence.
- As requisições usam `http.NewRequestWithContext`, portanto a chamada perdedora/estourada é cancelada em vez de ficar pendurada.
- Se uma API falhar rápido (404, JSON inválido, erro de rede), isso **não** encerra a busca: a outra ainda é aguardada até o fim do prazo.

Estrutura:

```
main.go                       # CLI: flags, formatação da saída, códigos de saída
internal/cep/cep.go           # tipo Endereco unificado + validação do CEP
internal/cep/buscador.go      # corrida entre as duas APIs (goroutines, channel, select)
internal/cep/buscador_test.go # testes com servidores HTTP fake
```

## Requisitos

- Go 1.21+ (sem dependências externas — apenas a biblioteca padrão)

## Como rodar

```bash
go run . 01153000
```

O CEP pode ser informado com ou sem máscara (`01153-000`). Sem argumento, usa `01153000` como padrão.

Saída esperada:

```
API:        BrasilAPI
CEP:        01153000
Logradouro: Rua Vitorino Carmilo
Bairro:     Barra Funda
Cidade:     São Paulo
Estado:     SP
Tempo:      102ms
```

Rodando várias vezes, a linha `API:` alterna entre `BrasilAPI` e `ViaCEP` conforme a rede — é exatamente a corrida acontecendo.

Compilando um binário:

```bash
go build -o buscacep .
./buscacep 01153-000
```

## Como testar

### Testes automatizados

Os testes usam servidores HTTP fake (`httptest`) com atrasos controlados, cobrindo: vitória da BrasilAPI, vitória do ViaCEP, timeout, uma API falhando (a outra deve vencer), as duas falhando e a validação do CEP.

```bash
go test -race ./...
```

### Testes manuais

Forçar o erro de timeout (a flag `-timeout` existe para isso; o padrão do desafio é `1s`):

```bash
go run . -timeout=1ms 01153000
```

```
erro: timeout — nenhuma API respondeu em 1ms
```

CEP inválido:

```bash
go run . 123
```

```
erro: CEP inválido: "123" (informe 8 dígitos, ex.: 01153000 ou 01153-000)
```

CEP inexistente (as duas APIs falham):

```bash
go run . 00000000
```

```
erro: as duas APIs falharam: BrasilAPI: status inesperado: 404 Not Found
ViaCEP: CEP 00000000 não encontrado
```

Em caso de erro, a mensagem vai para o `stderr` e o processo termina com código de saída `1`.
