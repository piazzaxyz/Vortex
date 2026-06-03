package collector

import (
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// redundancyDetector identifica quando o mesmo endpoint (mesmo metodo + path)
// e chamado varias vezes dentro de uma janela curta — sinal classico de
// requisicoes duplicadas/desnecessarias (ex: efeito disparando 2x, falta de
// cache/debounce, loop de polling acidental).
type redundancyDetector struct {
	mu     sync.Mutex
	window time.Duration
	limit  int
	hits   map[string][]time.Time
	// fired evita reemitir o alerta a cada nova chamada acima do limite dentro
	// da mesma rajada.
	fired map[string]time.Time
}

func newRedundancyDetector(window time.Duration, limit int) *redundancyDetector {
	return &redundancyDetector{
		window: window,
		limit:  limit,
		hits:   make(map[string][]time.Time),
		fired:  make(map[string]time.Time),
	}
}

// normalize gera uma chave estavel removendo parametros volateis e ordenando a
// query, para que "?_=123" e cache-busters nao escondam a duplicidade.
func normalize(method, rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return method + " " + rawURL
	}
	q := u.Query()
	for _, k := range []string{"_", "t", "ts", "timestamp", "cacheBust", "rand", "v"} {
		q.Del(k)
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
	}
	return method + " " + u.Scheme + "://" + u.Host + u.Path + "?" + b.String()
}

// check registra uma chamada e devolve (chave, vezes, redundante).
func (d *redundancyDetector) check(method, rawURL string) (string, int, bool) {
	key := normalize(method, rawURL)
	now := time.Now()

	d.mu.Lock()
	defer d.mu.Unlock()

	kept := d.hits[key][:0]
	for _, t := range d.hits[key] {
		if now.Sub(t) < d.window {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	d.hits[key] = kept

	if len(kept) < d.limit {
		return key, len(kept), false
	}
	// Throttle: nao reemite mais de uma vez por janela para a mesma chave.
	if last, ok := d.fired[key]; ok && now.Sub(last) < d.window {
		return key, len(kept), false
	}
	d.fired[key] = now
	return key, len(kept), true
}
