// Package config gerencia os ambientes de QA do Vortex (dev/staging/prod, etc.)
// e suas URLs, persistidos num arquivo .vortex.json versionavel no projeto.
package config

import (
	"encoding/json"
	"errors"
	"os"
)

// Environment e um conjunto nomeado de URLs (ex: "dev", "staging", "prod").
type Environment struct {
	Name string   `json:"name"`
	URLs []string `json:"urls"`
}

// Config e o documento persistido em .vortex.json.
type Config struct {
	ActiveEnv    string        `json:"activeEnv"`
	Environments []Environment `json:"environments"`

	path string // caminho do arquivo (nao serializado)
}

// Load le o arquivo. Se nao existir, devolve uma config padrao (com um ambiente
// "dev" vazio) sem gravar nada em disco.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{
			ActiveEnv:    "dev",
			Environments: []Environment{{Name: "dev", URLs: []string{}}},
			path:         path,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	c := &Config{path: path}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, err
	}
	if len(c.Environments) > 0 && c.Active() == nil {
		c.ActiveEnv = c.Environments[0].Name
	}
	return c, nil
}

// Save grava a config formatada (legivel e diff-friendly) no arquivo.
func (c *Config) Save() error {
	if c.path == "" {
		return errors.New("config sem caminho definido")
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.path, append(data, '\n'), 0o644)
}

// Active devolve o ambiente ativo, ou nil se nao houver.
func (c *Config) Active() *Environment {
	for i := range c.Environments {
		if c.Environments[i].Name == c.ActiveEnv {
			return &c.Environments[i]
		}
	}
	return nil
}

// ActiveIndex devolve o indice do ambiente ativo (ou -1).
func (c *Config) ActiveIndex() int {
	for i := range c.Environments {
		if c.Environments[i].Name == c.ActiveEnv {
			return i
		}
	}
	return -1
}

// SetActiveByIndex define o ambiente ativo pela posicao (com wrap-around).
func (c *Config) SetActiveByIndex(i int) {
	n := len(c.Environments)
	if n == 0 {
		return
	}
	i = ((i % n) + n) % n
	c.ActiveEnv = c.Environments[i].Name
}

// AddEnv cria um ambiente novo (ignora se ja existir) e o torna ativo.
func (c *Config) AddEnv(name string) {
	for _, e := range c.Environments {
		if e.Name == name {
			c.ActiveEnv = name
			return
		}
	}
	c.Environments = append(c.Environments, Environment{Name: name, URLs: []string{}})
	c.ActiveEnv = name
}

// RemoveActiveEnv remove o ambiente ativo e ativa o anterior (se houver).
func (c *Config) RemoveActiveEnv() {
	i := c.ActiveIndex()
	if i < 0 {
		return
	}
	c.Environments = append(c.Environments[:i], c.Environments[i+1:]...)
	if len(c.Environments) == 0 {
		c.ActiveEnv = ""
		return
	}
	if i >= len(c.Environments) {
		i = len(c.Environments) - 1
	}
	c.ActiveEnv = c.Environments[i].Name
}

// AddURL adiciona uma URL ao ambiente ativo (ignora duplicatas).
func (c *Config) AddURL(url string) {
	env := c.Active()
	if env == nil {
		return
	}
	for _, u := range env.URLs {
		if u == url {
			return
		}
	}
	env.URLs = append(env.URLs, url)
}

// RemoveURL remove a URL na posicao i do ambiente ativo.
func (c *Config) RemoveURL(i int) {
	env := c.Active()
	if env == nil || i < 0 || i >= len(env.URLs) {
		return
	}
	env.URLs = append(env.URLs[:i], env.URLs[i+1:]...)
}
