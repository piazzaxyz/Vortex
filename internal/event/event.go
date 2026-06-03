// Package event define o modelo de dados unificado que flui do coletor (CDP)
// para a TUI e para o gravador de sessao (NDJSON).
package event

import "time"

// Kind classifica a natureza do evento.
type Kind string

const (
	KindConsole   Kind = "CONSOLE"   // console.error / warning / log relevante
	KindException Kind = "EXCEPTION" // excecao JS nao capturada
	KindNetwork   Kind = "NETWORK"   // requisicao concluida (com status)
	KindNetFail   Kind = "NET_FAIL"  // requisicao falhou (CORS, timeout, ERR_*)
	KindLog       Kind = "LOG"       // entrada do dominio Log (network/security/deprecation)
	KindAlert     Kind = "ALERT"     // alerta derivado (ex: redundancia)
	KindSystem    Kind = "SYSTEM"    // mensagens do proprio Vortex (conexao, etc.)
)

// Category e a classificacao semantica do problema — o coracao do valor da
// ferramenta. Permite filtrar "o que e cada coisa".
type Category string

const (
	CatCORS        Category = "CORS"
	CatNetwork     Category = "NETWORK"
	CatLib         Category = "LIB"
	CatApp         Category = "APP"
	CatSecurity    Category = "SECURITY"
	CatDeprecation Category = "DEPRECATION"
	CatPerf        Category = "PERF"
	CatOK          Category = "OK"
	CatSystem      Category = "SYSTEM"
)

// Level segue a convencao do browser: error, warning, info, verbose.
type Level string

const (
	LevelError   Level = "error"
	LevelWarning Level = "warning"
	LevelInfo    Level = "info"
	LevelVerbose Level = "verbose"
)

// Event e a unidade canonica de informacao. Um unico tipo serve a todos os
// paineis da TUI e a uma linha do arquivo NDJSON de sessao.
type Event struct {
	Time     time.Time `json:"time"`
	Kind     Kind      `json:"kind"`
	Category Category  `json:"category"`
	Level    Level     `json:"level,omitempty"`

	// Campos de rede.
	Method     string `json:"method,omitempty"`
	Status     int    `json:"status,omitempty"`
	StatusText string `json:"statusText,omitempty"`
	URL        string `json:"url,omitempty"`
	MimeType   string `json:"mimeType,omitempty"`
	DurMS      int64  `json:"durMs,omitempty"`
	ReqID      string `json:"reqId,omitempty"`

	// Conteudo geral.
	Message string `json:"message,omitempty"`
	Stack   string `json:"stack,omitempty"`
	Body    string `json:"body,omitempty"`

	// Para alertas de redundancia.
	Count int `json:"count,omitempty"`
}

// IsError indica se o evento representa algo que merece atencao do QA.
func (e Event) IsError() bool {
	switch e.Kind {
	case KindException, KindNetFail:
		return true
	case KindConsole, KindLog:
		return e.Level == LevelError
	case KindNetwork:
		return e.Status >= 400
	}
	return false
}

// IsAlert decide se o evento aparece no painel de Alertas (subconjunto curado).
func (e Event) IsAlert() bool {
	if e.Kind == KindAlert || e.Kind == KindException || e.Kind == KindNetFail {
		return true
	}
	if e.Kind == KindNetwork && e.Status >= 400 {
		return true
	}
	if e.Category == CatCORS || e.Category == CatSecurity {
		return true
	}
	return false
}
