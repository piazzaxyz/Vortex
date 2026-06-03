// Package browser detecta e inicia navegadores baseados em Chromium em modo de
// debug remoto (CDP). Todos os navegadores Chromium — Chrome, Edge, Brave,
// Opera, Vivaldi, Arc, Chromium — expoem o MESMO protocolo CDP via
// --remote-debugging-port, entao o coletor do Vortex funciona com qualquer um
// deles sem alteracao. Este pacote so cuida de achar o executavel e subir o
// processo.
//
// Firefox e Safari NAO falam CDP (usam WebDriver BiDi e o protocolo do WebKit,
// respectivamente) e portanto nao sao suportados por este caminho.
package browser

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Browser e um navegador Chromium detectado no sistema.
type Browser struct {
	Name string // identificador curto: chrome, edge, brave, opera, vivaldi, chromium
	Path string // caminho do executavel
}

// Detect retorna todos os navegadores Chromium instalados, em ordem de
// preferencia.
func Detect() []Browser {
	var found []Browser
	for _, c := range candidates() {
		for _, p := range c.paths {
			if p == "" {
				continue
			}
			if _, err := os.Stat(p); err == nil {
				found = append(found, Browser{Name: c.name, Path: p})
				break
			}
		}
	}
	return found
}

// Resolve escolhe um navegador a partir de uma indicacao do usuario, que pode
// ser: vazio (auto: primeiro instalado), um nome conhecido (ex: "edge") ou um
// caminho explicito para um executavel.
func Resolve(nameOrPath string) (Browser, error) {
	nameOrPath = strings.TrimSpace(nameOrPath)

	// Caminho explicito.
	if looksLikePath(nameOrPath) {
		if _, err := os.Stat(nameOrPath); err != nil {
			return Browser{}, fmt.Errorf("executavel nao encontrado: %s", nameOrPath)
		}
		name := strings.TrimSuffix(strings.ToLower(filepath.Base(nameOrPath)), ".exe")
		return Browser{Name: name, Path: nameOrPath}, nil
	}

	installed := Detect()
	if len(installed) == 0 {
		return Browser{}, fmt.Errorf("nenhum navegador Chromium encontrado no sistema")
	}

	// Auto: primeiro instalado.
	if nameOrPath == "" {
		return installed[0], nil
	}

	// Por nome conhecido.
	want := strings.ToLower(nameOrPath)
	for _, b := range installed {
		if b.Name == want {
			return b, nil
		}
	}
	return Browser{}, fmt.Errorf("navegador %q nao encontrado; instalados: %s",
		nameOrPath, strings.Join(Names(installed), ", "))
}

// Launch sobe o navegador em modo debug com um perfil temporario dedicado (para
// nao colidir com uma instancia ja aberta no perfil padrao).
func (b Browser) Launch(port int) (*exec.Cmd, error) {
	userDir := filepath.Join(os.TempDir(), "vortex-"+b.Name)
	cmd := exec.Command(b.Path,
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir="+userDir,
		"--no-first-run",
		"--no-default-browser-check",
		"about:blank",
	)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// Names extrai os nomes de uma lista de navegadores.
func Names(bs []Browser) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		out[i] = b.Name
	}
	return out
}

func looksLikePath(s string) bool {
	return strings.ContainsAny(s, `/\`) || strings.HasSuffix(strings.ToLower(s), ".exe")
}

type candidate struct {
	name  string
	paths []string
}

func candidates() []candidate {
	switch runtime.GOOS {
	case "windows":
		return windowsCandidates()
	case "darwin":
		return darwinCandidates()
	default:
		return linuxCandidates()
	}
}

func windowsCandidates() []candidate {
	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	la := os.Getenv("LocalAppData")
	j := func(base, rel string) string {
		if base == "" {
			return ""
		}
		return filepath.Join(base, rel)
	}
	return []candidate{
		{"chrome", []string{
			j(pf, `Google\Chrome\Application\chrome.exe`),
			j(pf86, `Google\Chrome\Application\chrome.exe`),
			j(la, `Google\Chrome\Application\chrome.exe`),
		}},
		{"edge", []string{
			j(pf86, `Microsoft\Edge\Application\msedge.exe`),
			j(pf, `Microsoft\Edge\Application\msedge.exe`),
		}},
		{"brave", []string{
			j(pf, `BraveSoftware\Brave-Browser\Application\brave.exe`),
			j(pf86, `BraveSoftware\Brave-Browser\Application\brave.exe`),
			j(la, `BraveSoftware\Brave-Browser\Application\brave.exe`),
		}},
		{"vivaldi", []string{
			j(la, `Vivaldi\Application\vivaldi.exe`),
			j(pf, `Vivaldi\Application\vivaldi.exe`),
		}},
		{"opera", []string{
			j(la, `Programs\Opera\opera.exe`),
			j(la, `Programs\Opera GX\opera.exe`),
		}},
		{"chromium", []string{
			j(la, `Chromium\Application\chrome.exe`),
			j(pf, `Chromium\Application\chrome.exe`),
		}},
	}
}

func darwinCandidates() []candidate {
	return []candidate{
		{"chrome", []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}},
		{"edge", []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}},
		{"brave", []string{"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"}},
		{"vivaldi", []string{"/Applications/Vivaldi.app/Contents/MacOS/Vivaldi"}},
		{"opera", []string{"/Applications/Opera.app/Contents/MacOS/Opera"}},
		{"arc", []string{"/Applications/Arc.app/Contents/MacOS/Arc"}},
		{"chromium", []string{"/Applications/Chromium.app/Contents/MacOS/Chromium"}},
	}
}

func linuxCandidates() []candidate {
	lookup := func(names ...string) []string {
		var paths []string
		for _, n := range names {
			if p, err := exec.LookPath(n); err == nil {
				paths = append(paths, p)
			}
		}
		return paths
	}
	return []candidate{
		{"chrome", lookup("google-chrome", "google-chrome-stable", "chrome")},
		{"edge", lookup("microsoft-edge", "microsoft-edge-stable")},
		{"brave", lookup("brave-browser", "brave")},
		{"vivaldi", lookup("vivaldi", "vivaldi-stable")},
		{"opera", lookup("opera")},
		{"chromium", lookup("chromium", "chromium-browser")},
	}
}
