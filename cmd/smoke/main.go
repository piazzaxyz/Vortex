// Smoke test manual: sobe um Chromium (Edge) em modo debug headless, anexa o
// coletor e dispara erros sinteticos para validar a captura CDP ponta a ponta.
// Nao faz parte do produto; util so para desenvolvimento.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/chromedp/chromedp"

	"vortex/internal/collector"
)

func main() {
	bin := os.Getenv("BROWSER_BIN")
	if bin == "" {
		bin = `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`
	}
	port := 9333
	userDir := filepath.Join(os.TempDir(), "vortex-smoke")
	cmd := exec.Command(bin,
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir="+userDir,
		"--headless=new",
		"--no-first-run",
		"--no-default-browser-check",
		"about:blank",
	)
	if err := cmd.Start(); err != nil {
		die("launch: %v", err)
	}
	defer cmd.Process.Kill()

	if err := waitFor(port, 15*time.Second); err != nil {
		die("wait: %v", err)
	}
	browserWS, pages, err := collector.Discover("127.0.0.1", port)
	if err != nil || len(pages) == 0 {
		die("discover: %v (pages=%d)", err, len(pages))
	}
	fmt.Printf("conectado, %d aba(s); usando %s\n", len(pages), pages[0].URL)

	ctx, cancel, err := collector.Connect(context.Background(), browserWS, pages[0].ID)
	if err != nil {
		die("connect: %v", err)
	}
	defer cancel()

	col := collector.New(ctx, nil, collector.Config{RedundancyWindow: 5 * time.Second, RedundancyLimit: 3})
	if err := col.Start(); err != nil {
		die("start: %v", err)
	}

	go func() {
		for e := range col.Events() {
			fmt.Printf("[%-9s] %-11s %s%s\n", e.Kind, e.Category, e.Method+statusStr(e.Status), trunc(e.Message, 90))
		}
	}()

	// Dispara cenarios sinteticos.
	_ = chromedp.Run(ctx, chromedp.Navigate("https://example.org/"))
	time.Sleep(800 * time.Millisecond)
	js := `
		console.error('vortex-test: erro de console');
		for (let i=0;i<5;i++){ fetch('https://example.org/missing-endpoint'); }
		fetch('https://cross.example.invalid/data').catch(()=>{});
		setTimeout(()=>{ throw new Error('vortex-test: excecao nao capturada'); }, 50);
	`
	_ = chromedp.Run(ctx, chromedp.Evaluate(js, nil))
	time.Sleep(2 * time.Second)

	// Valida a navegacao disparada pelo painel de ambientes.
	fmt.Println("--- col.Navigate(https://example.net/) ---")
	if err := col.Navigate("https://example.net/"); err != nil {
		fmt.Println("navigate erro:", err)
	}

	time.Sleep(3 * time.Second)
	fmt.Println("smoke ok")
}

func statusStr(s int) string {
	if s == 0 {
		return " "
	}
	return fmt.Sprintf(" %d ", s)
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func waitFor(port int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, _, err := collector.Discover("127.0.0.1", port); err == nil {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("timeout")
}

func die(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, "smoke: "+format+"\n", a...)
	os.Exit(1)
}
