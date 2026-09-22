package middleware

import (
	"net/http"

	corslib "github.com/go-chi/cors"
)

// CORS configures the server's cross-origin request policy.
func CORS(next http.Handler) http.Handler {
	// Preserve the default policy for callers that do not need customization.
	return CORSWithOrigins([]string{"*"}, next)
}

// CORSWithOrigins configures the server to allow the supplied origins.
func CORSWithOrigins(allowedOrigins []string, next http.Handler) http.Handler {
	// Preserve the default HTTP methods for callers customizing only origins.
	return CORSWithConfig(allowedOrigins, []string{"GET", "HEAD", "OPTIONS"}, next)
}

// CORSWithConfig configures the server with allowed origins and methods.
func CORSWithConfig(allowedOrigins, allowedMethods []string, next http.Handler) http.Handler {
	// Preserve the default headers and preflight cache for callers customizing
	// only origins and methods.
	return CORSWithOptions(corslib.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   allowedMethods,
		AllowedHeaders:   []string{"*"},
		ExposedHeaders:   []string{"Icy-MetaInt", "Icy-Metaint", "icy-name", "icy-genre", "icy-br", "icy-description", "icy-url", "icy-pub", "ice-audio-info"},
		AllowCredentials: false,
		MaxAge:           300,
	}, next)
}

// CORSWithOptions configures the server with the supplied CORS options.
func CORSWithOptions(options corslib.Options, next http.Handler) http.Handler {
	// Radio UIs are often hosted off this origin, including file:// (null).
	return corslib.Handler(options)(next)
}
