package middleware

import (
	"net/http"

	corslib "github.com/go-chi/cors"
)

// CORS configures the server's cross-origin request policy.
func CORS(next http.Handler) http.Handler {
	// Radio UIs are often hosted off this origin, including file:// (null).
	return corslib.Handler(corslib.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "HEAD", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		ExposedHeaders:   []string{"Icy-MetaInt", "Icy-Metaint", "icy-name", "icy-genre", "icy-br", "icy-description", "icy-url", "icy-pub", "ice-audio-info"},
		AllowCredentials: false,
		MaxAge:           300,
	})(next)
}
