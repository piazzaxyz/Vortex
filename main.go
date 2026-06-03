// Vortex — TUI de apoio a QA. Anexa-se a um Chrome em modo debug e captura,
// classifica e grava erros de console, excecoes, falhas de rede e requisicoes
// redundantes enquanto voce navega manualmente.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"vortex/internal/browser"
	"vortex/internal/collector"
	"vortex/internal/config"
	"vortex/internal/recorder"
	"vortex/internal/tui"
)

func main() {
	host := flag.String("host", "127.0.0.1", "host do Chrome em modo debug")
	port := flag.Int("port", 9222, "porta de remote debugging do Chrome")
	tabIdx := flag.Int("tab", -1, "indice da aba a monitorar (ver -list); -1 = primeira")
	session := flag.String("session", "", "arquivo NDJSON de sessao (padrao: vortex-<timestamp>.ndjson)")
	launch := flag.Bool("launch", false, "inicia o navegador em modo debug automaticamente")
	browserName := flag.String("browser", "", "navegador para -launch: nome (chrome|edge|brave|opera|vivaldi|chromium) ou caminho do executavel; vazio = auto")
	browsers := flag.Bool("browsers", false, "lista os navegadores Chromium detectados e sai")
	list := flag.Bool("list", false, "lista as abas disponiveis e sai")
	window := flag.Duration("window", 5*time.Second, "janela de deteccao de redundancia")
	limit := flag.Int("limit", 3, "numero de chamadas iguais que dispara alerta de redundancia")
	envFile := flag.String("env-file", ".vortex.json", "arquivo de ambientes/URLs de QA")
	flag.Parse()

	if *browsers {
		detected := browser.Detect()
		if len(detected) == 0 {
			fmt.Println("Nenhum navegador Chromium detectado.")
			return
		}
		fmt.Println("Navegadores Chromium detectados:")
		for _, b := range detected {
			fmt.Printf("  %-9s %s\n", b.Name, b.Path)
		}
		return
	}

	if *launch {
		b, err := browser.Resolve(*browserName)
		if err != nil {
			fatalf("%v", err)
		}
		if _, err := b.Launch(*port); err != nil {
			fatalf("falha ao iniciar %s: %v", b.Name, err)
		}
		fmt.Printf("Iniciando %s em modo debug (porta %d)…\n", b.Name, *port)
		if err := waitForChrome(*host, *port, 15*time.Second); err != nil {
			fatalf("navegador iniciado mas o endpoint de debug nao respondeu: %v", err)
		}
	}

	browserWS, pages, err := collector.Discover(*host, *port)
	if err != nil {
		printConnectHelp(*host, *port)
		fatalf("%v", err)
	}
	if len(pages) == 0 {
		fatalf("nenhuma aba (target tipo 'page') encontrada em %s:%d. Abra uma aba no Chrome.", *host, *port)
	}

	if *list {
		fmt.Printf("Abas disponiveis em %s:%d:\n", *host, *port)
		for i, p := range pages {
			fmt.Printf("  [%d] %s\n      %s\n", i, p.Title, p.URL)
		}
		return
	}

	idx := *tabIdx
	if idx < 0 {
		idx = 0
	}
	if idx >= len(pages) {
		fatalf("indice de aba %d invalido: ha %d aba(s). Use -list.", idx, len(pages))
	}
	chosen := pages[idx]

	sessionFile := *session
	if sessionFile == "" {
		sessionFile = fmt.Sprintf("vortex-%s.ndjson", time.Now().Format("20060102-150405"))
	}
	rec, err := recorder.New(sessionFile)
	if err != nil {
		fatalf("nao foi possivel criar o arquivo de sessao: %v", err)
	}
	defer rec.Close()

	cfg, err := config.Load(*envFile)
	if err != nil {
		fatalf("nao foi possivel ler %s: %v", *envFile, err)
	}

	ctx, cancel, err := collector.Connect(context.Background(), browserWS, chosen.ID)
	if err != nil {
		fatalf("%v", err)
	}
	defer cancel()

	col := collector.New(ctx, rec, collector.Config{
		RedundancyWindow: *window,
		RedundancyLimit:  *limit,
	})
	if err := col.Start(); err != nil {
		fatalf("%v", err)
	}

	model := tui.New(col.Events(), col.FetchBody, col.Navigate, cfg, sessionFile, chosen.URL)
	prog := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fatalf("erro na TUI: %v", err)
	}
	fmt.Printf("Sessao gravada em %s\n", sessionFile)
}

func fatalf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "vortex: "+format+"\n", args...)
	os.Exit(1)
}

func printConnectHelp(host string, port int) {
	fmt.Fprintf(os.Stderr, `
Nao consegui falar com um navegador em %s:%d.

O Vortex funciona com QUALQUER navegador Chromium (Chrome, Edge, Brave, Opera,
Vivaldi, Arc, Chromium). Inicie um deles com a porta de debug aberta:

  Windows:  msedge.exe  --remote-debugging-port=%d --user-data-dir="%%TEMP%%\vortex"
            chrome.exe  --remote-debugging-port=%d --user-data-dir="%%TEMP%%\vortex"
  macOS:    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --remote-debugging-port=%d --user-data-dir=/tmp/vortex
  Linux:    google-chrome --remote-debugging-port=%d --user-data-dir=/tmp/vortex

Ou deixe o Vortex abrir automaticamente:  vortex -launch
Para escolher qual:  vortex -launch -browser edge   (veja -browsers)

`, host, port, port, port, port, port)
	if detected := browser.Detect(); len(detected) > 0 {
		fmt.Fprintf(os.Stderr, "Detectados neste sistema: %s\n\n", strings.Join(browser.Names(detected), ", "))
	}
}

func waitForChrome(host string, port int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, _, err := collector.Discover(host, port); err == nil {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("timeout apos %s", timeout)
}
