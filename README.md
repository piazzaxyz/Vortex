# Vortex

TUI de apoio a QA. O Vortex anexa-se a um navegador **Chromium** que você já está
usando (via [Chrome DevTools Protocol](https://chromedevtools.github.io/devtools-protocol/)),
e captura, classifica e grava em tempo real:

- **Erros de console** e **exceções** não capturadas (com stack trace);
- **Falhas de rede** — método HTTP, status, corpo da resposta, timing;
- **CORS / segurança / deprecações**, distinguindo erro de **lib** vs. erro do seu **código**;
- **Requisições redundantes** — mesmo endpoint chamado N vezes numa janela curta.

Tudo numa tabela ao vivo com filtros, painel de detalhes e gravação da sessão em
NDJSON para replay/relatório.

## Requisitos

- [Go](https://go.dev/dl/) 1.22+
- Um navegador **Chromium**: Chrome, Edge, Brave, Opera, Vivaldi, Arc ou Chromium.

## Instalação

```sh
go install github.com/piazzaxyz/Vortex@latest
# ou, a partir do clone:
go build -o vortex .
```

Funciona em **Windows, macOS e Linux** (incluindo Arch, Debian, Fedora, etc.) — é
Go puro, sem dependências de C.

## Uso

```sh
# Abre um navegador em modo debug e começa a monitorar:
vortex -launch                 # auto: primeiro navegador instalado
vortex -launch -browser edge   # escolhe qual (ver -browsers)

# Ou conecte a um navegador já aberto em modo debug:
vortex                         # conecta em 127.0.0.1:9222

vortex -browsers               # lista os navegadores Chromium detectados
vortex -list                   # lista as abas disponíveis
```

Para abrir o navegador manualmente em modo debug:

```sh
# Windows
chrome.exe --remote-debugging-port=9222 --user-data-dir="%TEMP%\vortex"
msedge.exe --remote-debugging-port=9222 --user-data-dir="%TEMP%\vortex"

# Linux (Arch: instale via pacman -S chromium / brave-bin do AUR)
google-chrome --remote-debugging-port=9222 --user-data-dir=/tmp/vortex
chromium      --remote-debugging-port=9222 --user-data-dir=/tmp/vortex

# macOS
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
  --remote-debugging-port=9222 --user-data-dir=/tmp/vortex
```

### Flags

| Flag | Padrão | Descrição |
|------|--------|-----------|
| `-host` | `127.0.0.1` | Host do navegador em modo debug |
| `-port` | `9222` | Porta de remote debugging |
| `-launch` | `false` | Sobe o navegador automaticamente |
| `-browser` | auto | Navegador do `-launch`: nome ou caminho do executável |
| `-browsers` | | Lista os navegadores detectados e sai |
| `-tab` | primeira | Índice da aba a monitorar (ver `-list`) |
| `-list` | | Lista as abas e sai |
| `-session` | `vortex-<timestamp>.ndjson` | Arquivo de gravação da sessão |
| `-window` | `5s` | Janela de detecção de redundância |
| `-limit` | `3` | Nº de chamadas iguais que dispara o alerta |
| `-env-file` | `.vortex.json` | Arquivo de ambientes/URLs de QA |

### Teclas

`1-4` filtros (Todos/Console/Network/Alertas) · `↑↓` navegar · `e` ambientes ·
`tab` alterna foco tabela/detalhe · `enter` busca o corpo da resposta · `f`
seguir ao vivo · `c` limpar · `q` sair.

### Ambientes (dev/staging/prod)

Pressione `e` na TUI para abrir o gerenciador de ambientes. Você registra as URLs
que quer testar, agrupadas por ambiente (dev/staging/prod), e troca entre eles na
hora. Selecionar uma URL (`enter`) manda o navegador anexado abrir ela.

Dentro do painel: `←/→` troca de ambiente · `↑/↓` seleciona URL · `enter` navega ·
`a` adiciona URL · `d` remove URL · `n` novo ambiente · `D` remove ambiente · `esc`
fecha. Tudo é persistido em `.vortex.json` (versionável no git):

```json
{
  "activeEnv": "dev",
  "environments": [
    { "name": "dev",     "urls": ["http://localhost:3000", "http://localhost:3000/login"] },
    { "name": "staging", "urls": ["https://staging.app.com"] },
    { "name": "prod",    "urls": ["https://app.com"] }
  ]
}
```

## Arquitetura

```
collector/  conexão CDP + tradução dos eventos (console, runtime, log, network)
browser/    detecção e launch de qualquer navegador Chromium (Win/macOS/Linux)
config/     ambientes/URLs de QA persistidos em .vortex.json
event/      modelo unificado de evento
recorder/   gravação NDJSON da sessão
tui/        interface (Bubble Tea + Lipgloss) + painel de ambientes
```

## Limitações

Funciona com **qualquer navegador Chromium**. **Firefox** (que usa WebDriver BiDi)
e **Safari** (protocolo do WebKit) não falam CDP e não são suportados por este
caminho.

## Licença

MIT
