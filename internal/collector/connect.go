package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// Target representa uma aba/contexto exposto pelo Chrome em modo debug.
type Target struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// Discover consulta os endpoints HTTP do Chrome (/json/version e /json) para
// obter o websocket do browser e a lista de abas disponiveis.
func Discover(host string, port int) (browserWS string, pages []Target, err error) {
	base := fmt.Sprintf("http://%s:%d", host, port)
	client := &http.Client{Timeout: 5 * time.Second}

	var ver struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := getJSON(client, base+"/json/version", &ver); err != nil {
		return "", nil, fmt.Errorf("nao foi possivel falar com o Chrome em %s: %w", base, err)
	}

	var all []Target
	if err := getJSON(client, base+"/json", &all); err != nil {
		return ver.WebSocketDebuggerURL, nil, err
	}
	for _, t := range all {
		if t.Type == "page" {
			pages = append(pages, t)
		}
	}
	return ver.WebSocketDebuggerURL, pages, nil
}

// Connect anexa-se a uma aba existente (sem abrir nova janela) e devolve um
// contexto chromedp pronto para uso, mais a funcao de cancelamento.
func Connect(parent context.Context, browserWS, targetID string) (context.Context, context.CancelFunc, error) {
	allocCtx, cancelAlloc := chromedp.NewRemoteAllocator(parent, browserWS)
	taskCtx, cancelTask := chromedp.NewContext(allocCtx, chromedp.WithTargetID(target.ID(targetID)))
	cancel := func() {
		cancelTask()
		cancelAlloc()
	}
	// Forca a conexao real (o NewContext e preguicoso).
	if err := chromedp.Run(taskCtx); err != nil {
		cancel()
		return nil, nil, fmt.Errorf("anexando ao alvo %s: %w", targetID, err)
	}
	return taskCtx, cancel, nil
}

func getJSON(client *http.Client, url string, v interface{}) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
