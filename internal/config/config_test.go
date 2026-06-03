package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultWhenMissing(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.ActiveEnv != "dev" || len(c.Environments) != 1 {
		t.Fatalf("default inesperado: %+v", c)
	}
	if c.Active() == nil {
		t.Fatal("Active() nil no default")
	}
}

func TestURLLifecycle(t *testing.T) {
	c := &Config{ActiveEnv: "dev", Environments: []Environment{{Name: "dev"}}}
	c.AddURL("https://a")
	c.AddURL("https://a") // duplicata ignorada
	c.AddURL("https://b")
	if got := len(c.Active().URLs); got != 2 {
		t.Fatalf("esperava 2 URLs, veio %d", got)
	}
	c.RemoveURL(0)
	if c.Active().URLs[0] != "https://b" {
		t.Fatalf("remocao errada: %v", c.Active().URLs)
	}
}

func TestEnvSwitchAndRemove(t *testing.T) {
	c := &Config{ActiveEnv: "dev", Environments: []Environment{{Name: "dev"}}}
	c.AddEnv("staging")
	c.AddEnv("prod")
	if c.ActiveEnv != "prod" {
		t.Fatalf("AddEnv deveria ativar prod, veio %s", c.ActiveEnv)
	}
	// Wrap-around: prod (idx 2) +1 -> dev (idx 0).
	c.SetActiveByIndex(c.ActiveIndex() + 1)
	if c.ActiveEnv != "dev" {
		t.Fatalf("wrap falhou: %s", c.ActiveEnv)
	}
	// Remover o ativo reativa um vizinho valido.
	c.SetActiveByIndex(1) // staging
	c.RemoveActiveEnv()
	if c.Active() == nil {
		t.Fatalf("apos remover, nenhum ativo: %+v", c)
	}
	if c.ActiveEnv == "staging" {
		t.Fatal("staging deveria ter sido removido")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".vortex.json")
	c := &Config{ActiveEnv: "staging", path: path, Environments: []Environment{
		{Name: "dev", URLs: []string{"http://localhost:3000"}},
		{Name: "staging", URLs: []string{"https://staging.app"}},
	}}
	if err := c.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.ActiveEnv != "staging" || len(got.Environments) != 2 {
		t.Fatalf("round-trip divergiu: %+v", got)
	}
	if got.Active().URLs[0] != "https://staging.app" {
		t.Fatalf("URLs nao preservadas: %+v", got.Active())
	}
}
