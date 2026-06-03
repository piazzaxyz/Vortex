// Package recorder persiste cada evento numa linha JSON (NDJSON), permitindo
// replay, comparacao entre sessoes e geracao de relatorio posterior.
package recorder

import (
	"bufio"
	"encoding/json"
	"os"
	"sync"

	"vortex/internal/event"
)

type Recorder struct {
	mu   sync.Mutex
	f    *os.File
	w    *bufio.Writer
	enc  *json.Encoder
	path string
}

// New abre (cria/truncando) o arquivo de sessao para escrita.
func New(path string) (*Recorder, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriter(f)
	return &Recorder{f: f, w: w, enc: json.NewEncoder(w), path: path}, nil
}

func (r *Recorder) Path() string { return r.path }

// Write serializa um evento como uma linha NDJSON. E seguro para concorrencia.
func (r *Recorder) Write(e event.Event) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_ = r.enc.Encode(e) // json.Encoder ja adiciona '\n'
	_ = r.w.Flush()
}

func (r *Recorder) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.w.Flush(); err != nil {
		return err
	}
	return r.f.Close()
}
