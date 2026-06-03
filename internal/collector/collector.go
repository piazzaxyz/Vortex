// Package collector conecta-se a um Chrome ja em execucao (via Chrome DevTools
// Protocol) e traduz os eventos de console, runtime, log e network no modelo
// unificado event.Event.
package collector

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	cdplog "github.com/chromedp/cdproto/log"

	"vortex/internal/event"
	"vortex/internal/recorder"
)

const (
	maxBodyBytes = 8 * 1024 // limite do corpo de resposta capturado
	chanBuffer   = 2048
)

// Collector orquestra a captura. Os listeners do chromedp rodam serialmente
// numa goroutine interna; nunca bloqueamos esse callback.
type Collector struct {
	ctx context.Context
	rec *recorder.Recorder
	out chan event.Event
	red *redundancyDetector

	// estado de correlacao de requests (preenchido apenas pelo listener serial).
	reqs map[network.RequestID]*reqState
}

type reqState struct {
	method    string
	url       string
	rtype     string
	status    int
	statusTxt string
	mime      string
	start     time.Time
}

// Config parametriza a deteccao de redundancia.
type Config struct {
	RedundancyWindow time.Duration
	RedundancyLimit  int
}

func New(ctx context.Context, rec *recorder.Recorder, cfg Config) *Collector {
	if cfg.RedundancyWindow <= 0 {
		cfg.RedundancyWindow = 5 * time.Second
	}
	if cfg.RedundancyLimit <= 0 {
		cfg.RedundancyLimit = 3
	}
	return &Collector{
		ctx:  ctx,
		rec:  rec,
		out:  make(chan event.Event, chanBuffer),
		red:  newRedundancyDetector(cfg.RedundancyWindow, cfg.RedundancyLimit),
		reqs: make(map[network.RequestID]*reqState),
	}
}

// Events expoe o canal de saida que a TUI consome.
func (c *Collector) Events() <-chan event.Event { return c.out }

// Start habilita os dominios CDP necessarios e registra o listener.
func (c *Collector) Start() error {
	if err := chromedp.Run(c.ctx,
		network.Enable(),
		cdplog.Enable(),
		runtime.Enable(),
	); err != nil {
		return fmt.Errorf("habilitando dominios CDP: %w", err)
	}
	chromedp.ListenTarget(c.ctx, c.handle)
	c.emit(event.Event{
		Kind:     event.KindSystem,
		Category: event.CatSystem,
		Level:    event.LevelInfo,
		Message:  "Conectado. Monitorando a aba ativa — interaja com a pagina normalmente.",
	})
	return nil
}

// FetchBody busca o corpo de uma resposta sob demanda (acionado pela TUI).
// Roda fora do listener para nao bloquear o stream de eventos.
func (c *Collector) FetchBody(reqID string) string {
	return c.fetchBody(network.RequestID(reqID))
}

// Navigate manda a aba anexada abrir uma URL (usado pelo painel de ambientes).
func (c *Collector) Navigate(url string) error {
	return chromedp.Run(c.ctx, chromedp.Navigate(url))
}

func (c *Collector) emit(e event.Event) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	c.rec.Write(e)
	select {
	case c.out <- e:
	default:
		// Canal cheio (TUI lenta): descartamos para nunca bloquear o listener.
		// O evento ja foi gravado no NDJSON, entao nada se perde no replay.
	}
}

// handle e o despachante central de eventos CDP.
func (c *Collector) handle(ev interface{}) {
	switch e := ev.(type) {
	case *runtime.EventConsoleAPICalled:
		c.onConsole(e)
	case *runtime.EventExceptionThrown:
		c.onException(e)
	case *cdplog.EventEntryAdded:
		c.onLog(e)
	case *network.EventRequestWillBeSent:
		c.onRequest(e)
	case *network.EventResponseReceived:
		c.onResponse(e)
	case *network.EventLoadingFinished:
		c.onFinished(e)
	case *network.EventLoadingFailed:
		c.onFailed(e)
	}
}

// ---- Console / Runtime ----

func (c *Collector) onConsole(e *runtime.EventConsoleAPICalled) {
	level := apiTypeToLevel(e.Type)
	if level == event.LevelVerbose || level == event.LevelInfo {
		return // reduz ruido: so erros e warnings de console
	}
	msg := argsToString(e.Args)
	stack := stackToString(e.StackTrace)
	c.emit(event.Event{
		Kind:     event.KindConsole,
		Category: Categorize(msg, stack),
		Level:    level,
		Message:  msg,
		Stack:    stack,
	})
}

func (c *Collector) onException(e *runtime.EventExceptionThrown) {
	d := e.ExceptionDetails
	if d == nil {
		return
	}
	msg := d.Text
	if d.Exception != nil && d.Exception.Description != "" {
		msg = d.Exception.Description
	}
	stack := stackToString(d.StackTrace)
	c.emit(event.Event{
		Kind:     event.KindException,
		Category: Categorize(msg, stack),
		Level:    event.LevelError,
		Message:  firstLine(msg),
		Stack:    stack,
		URL:      d.URL,
	})
}

func (c *Collector) onLog(e *cdplog.EventEntryAdded) {
	en := e.Entry
	if en == nil {
		return
	}
	level := logLevelToLevel(en.Level)
	if level == event.LevelVerbose {
		return
	}
	// "Failed to load resource" do dominio Log apenas repete o que os eventos
	// Network/NetFail ja reportam com mais detalhe — descartamos o duplicado.
	if en.Source == cdplog.SourceNetwork && strings.HasPrefix(en.Text, "Failed to load resource") {
		return
	}
	cat := logSourceToCategory(en.Source, en.Text)
	// So promovemos info de log quando e algo relevante (network/security/cors).
	if level == event.LevelInfo && cat == event.CatApp {
		return
	}
	c.emit(event.Event{
		Kind:     event.KindLog,
		Category: cat,
		Level:    level,
		Message:  en.Text,
		URL:      en.URL,
	})
}

// ---- Network ----

func (c *Collector) onRequest(e *network.EventRequestWillBeSent) {
	if e.Request == nil {
		return
	}
	st := &reqState{
		method: e.Request.Method,
		url:    e.Request.URL,
		rtype:  e.Type.String(),
	}
	if e.Timestamp != nil {
		st.start = e.Timestamp.Time()
	}
	c.reqs[e.RequestID] = st

	if key, n, redundant := c.red.check(st.method, st.url); redundant {
		c.emit(event.Event{
			Kind:     event.KindAlert,
			Category: event.CatPerf,
			Level:    event.LevelWarning,
			Method:   st.method,
			URL:      st.url,
			Count:    n,
			Message:  fmt.Sprintf("Requisicao redundante: %dx em janela curta — %s", n, key),
		})
	}
}

func (c *Collector) onResponse(e *network.EventResponseReceived) {
	st := c.reqs[e.RequestID]
	if st == nil || e.Response == nil {
		return
	}
	st.status = int(e.Response.Status)
	st.statusTxt = e.Response.StatusText
	st.mime = e.Response.MimeType
	if st.url == "" {
		st.url = e.Response.URL
	}
}

func (c *Collector) onFinished(e *network.EventLoadingFinished) {
	st := c.reqs[e.RequestID]
	if st == nil {
		return
	}
	delete(c.reqs, e.RequestID)

	dur := int64(0)
	if e.Timestamp != nil && !st.start.IsZero() {
		dur = e.Timestamp.Time().Sub(st.start).Milliseconds()
	}
	cat := event.CatOK
	if st.status >= 400 {
		cat = event.CatNetwork
	}
	ev := event.Event{
		Kind:       event.KindNetwork,
		Category:   cat,
		Method:     st.method,
		Status:     st.status,
		StatusText: st.statusTxt,
		URL:        st.url,
		MimeType:   st.mime,
		DurMS:      dur,
		ReqID:      string(e.RequestID),
		Message:    fmt.Sprintf("%s %d %s", st.method, st.status, st.url),
	}
	// Captura automatica do corpo para respostas de erro (o que o QA quer ver).
	if st.status >= 400 {
		reqID := e.RequestID
		go func() {
			body := c.fetchBody(reqID)
			if body != "" {
				ev.Body = body
			}
			c.emit(ev)
		}()
		return
	}
	c.emit(ev)
}

func (c *Collector) onFailed(e *network.EventLoadingFailed) {
	st := c.reqs[e.RequestID]
	method, reqURL := "", ""
	if st != nil {
		method, reqURL = st.method, st.url
		delete(c.reqs, e.RequestID)
	}
	cat := event.CatNetwork
	detail := e.ErrorText
	if e.CorsErrorStatus != nil {
		cat = event.CatCORS
		detail = fmt.Sprintf("CORS: %s (%s)", e.CorsErrorStatus.CorsError, e.ErrorText)
	} else if e.BlockedReason != "" {
		detail = fmt.Sprintf("%s (blocked: %s)", e.ErrorText, e.BlockedReason)
		if strings.Contains(strings.ToLower(string(e.BlockedReason)), "csp") {
			cat = event.CatSecurity
		}
	}
	if e.Canceled {
		// Cancelamentos sao comuns e raramente bugs; ignoramos.
		return
	}
	c.emit(event.Event{
		Kind:     event.KindNetFail,
		Category: cat,
		Level:    event.LevelError,
		Method:   method,
		URL:      reqURL,
		ReqID:    string(e.RequestID),
		Message:  fmt.Sprintf("%s %s — %s", method, reqURL, detail),
	})
}

func (c *Collector) fetchBody(reqID network.RequestID) string {
	var out string
	_ = chromedp.Run(c.ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		body, err := network.GetResponseBody(reqID).Do(ctx)
		if err != nil {
			return err
		}
		if len(body) > maxBodyBytes {
			body = body[:maxBodyBytes]
		}
		out = string(body)
		return nil
	}))
	return out
}

// ---- helpers de conversao ----

func apiTypeToLevel(t runtime.APIType) event.Level {
	switch t {
	case runtime.APITypeError, runtime.APITypeAssert:
		return event.LevelError
	case runtime.APITypeWarning:
		return event.LevelWarning
	case runtime.APITypeInfo:
		return event.LevelInfo
	default:
		return event.LevelVerbose
	}
}

func logLevelToLevel(l cdplog.Level) event.Level {
	switch l {
	case cdplog.LevelError:
		return event.LevelError
	case cdplog.LevelWarning:
		return event.LevelWarning
	case cdplog.LevelInfo:
		return event.LevelInfo
	default:
		return event.LevelVerbose
	}
}

func logSourceToCategory(s cdplog.Source, text string) event.Category {
	switch s {
	case cdplog.SourceSecurity:
		if reCORS.MatchString(text) {
			return event.CatCORS
		}
		return event.CatSecurity
	case cdplog.SourceNetwork:
		if reCORS.MatchString(text) {
			return event.CatCORS
		}
		return event.CatNetwork
	case cdplog.SourceDeprecation:
		return event.CatDeprecation
	default:
		return Categorize(text, "")
	}
}

func argsToString(args []*runtime.RemoteObject) string {
	parts := make([]string, 0, len(args))
	for _, a := range args {
		switch {
		case len(a.Value) > 0:
			parts = append(parts, strings.Trim(string(a.Value), `"`))
		case a.Description != "":
			parts = append(parts, a.Description)
		case a.UnserializableValue != "":
			parts = append(parts, string(a.UnserializableValue))
		default:
			parts = append(parts, string(a.Type))
		}
	}
	return strings.Join(parts, " ")
}

func stackToString(st *runtime.StackTrace) string {
	if st == nil {
		return ""
	}
	var b strings.Builder
	for _, f := range st.CallFrames {
		name := f.FunctionName
		if name == "" {
			name = "(anonymous)"
		}
		fmt.Fprintf(&b, "  at %s (%s:%d:%d)\n", name, f.URL, f.LineNumber+1, f.ColumnNumber+1)
	}
	return strings.TrimRight(b.String(), "\n")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
