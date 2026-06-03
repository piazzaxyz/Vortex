package collector

import (
	"regexp"

	"vortex/internal/event"
)

// Heuristicas de classificacao por texto/stack. A ideia e responder
// automaticamente "o que e cada coisa" sem o usuario precisar ler tudo.
var (
	reCORS = regexp.MustCompile(`(?i)CORS|Access-Control-Allow|cross-origin|preflight|same-origin`)
	reLib  = regexp.MustCompile(`(?i)node_modules|/vendor/|chunk-vendors|/dist/|cdn\.|unpkg|jsdelivr|cloudflare|googleapis|polyfill`)
	reNet  = regexp.MustCompile(`(?i)Failed to fetch|net::ERR|NetworkError|ERR_[A-Z_]+|Loading failed|timed out|timeout|connection refused`)
	reDepr = regexp.MustCompile(`(?i)deprecat|will be removed|no longer supported`)
)

// Categorize classifica uma mensagem (mais stack opcional) numa categoria
// semantica. A ordem importa: CORS e mais especifico que NETWORK.
func Categorize(text, stack string) event.Category {
	s := text + "\n" + stack
	switch {
	case reCORS.MatchString(s):
		return event.CatCORS
	case reDepr.MatchString(s):
		return event.CatDeprecation
	case reNet.MatchString(s):
		return event.CatNetwork
	case reLib.MatchString(stack), reLib.MatchString(text):
		return event.CatLib
	default:
		return event.CatApp
	}
}
