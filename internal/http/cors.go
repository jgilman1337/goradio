package http

import (
	stdhttp "net/http"

	"github.com/go-chi/cors"
)

// CORS configures the server's cross-origin request policy.
func CORS(next stdhttp.Handler) stdhttp.Handler {
	// Radio UIs are often hosted off this origin, including file:// (null).
	return cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "HEAD", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		ExposedHeaders:   []string{"Icy-MetaInt", "Icy-Metaint", "icy-name", "icy-genre", "icy-br", "icy-description", "icy-url", "icy-pub", "ice-audio-info"},
		AllowCredentials: false,
		MaxAge:           300,
	})(next)
}
