// Package main is the goradio HTTP server entrypoint.
package main

import (
	"context"
	"errors"
	stdhttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	corslib "github.com/go-chi/cors"
	"github.com/jgilman1337/goradio/internal/config"
	httpserver "github.com/jgilman1337/goradio/internal/http"
	"github.com/jgilman1337/goradio/internal/http/middleware"
	"github.com/jgilman1337/goradio/internal/http/pages"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/station"
)

// main discovers stations, serves HTTP, and shuts down on SIGINT/SIGTERM.
func main() {
	// Get the default logger.
	log := logger.Get()

	// Load process configuration from YAML and GORADIO_* environment variables.
	cfg, err := config.Parse()
	if err != nil {
		log.Error("unable to load configuration", "error", err)
		os.Exit(2)
	}
	if cfg == nil {
		return
	}

	if err := logger.Configure(cfg.Log.Level); err != nil {
		log.Error("invalid log level", "level", cfg.Log.Level, "error", err)
		os.Exit(2)
	}
	log = logger.Get()

	// Discover the stations to be served.
	if err := station.DiscoverStations(cfg.StationsRoot); err != nil {
		log.Error("unable to discover stations", "root", cfg.StationsRoot, "error", err)
		os.Exit(1)
	}
	log.Info("stations discovered", "root", cfg.StationsRoot, "count", station.NewStore().Len())

	// Rescan manifests until shutdown so new, edited, and deleted stations
	// apply without restarting the process.
	watchCtx, watchCancel := context.WithCancel(context.Background())
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		station.WatchStations(watchCtx, cfg.StationsRoot, station.ManifestWatchInterval)
	}()

	// Create the Chi router.
	router := chi.NewRouter()

	// Add middlewares.
	router.Use(middleware.AccessLogger)
	router.Use(func(next stdhttp.Handler) stdhttp.Handler {
		// Apply the configured cross-origin request policy to every route.
		return middleware.CORSWithOptions(corslib.Options{
			AllowedOrigins:   cfg.CORS.AllowedOrigins,
			AllowedMethods:   cfg.CORS.AllowedMethods,
			AllowedHeaders:   cfg.CORS.AllowedHeaders,
			ExposedHeaders:   cfg.CORS.ExposedHeaders,
			AllowCredentials: cfg.CORS.AllowCredentials,
			MaxAge:           cfg.CORS.MaxAge,
		}, next)
	})

	// Create the handler for individual stations and the public station list.
	stationStore := station.NewStore()
	stationHandler := stationhttp.New(stationStore, log)

	// Register the about page and station routes. The public station list is
	// registered with the station routes because that group owns /stations.
	pages.RegisterRoutes(router)
	stationHandler.RegisterRoutes(router)
	// Expose the authoritative server version to the player and other clients.
	router.Get(httpserver.VersionPath, httpserver.ServeVersion)

	// Register public assets after API routes so the catch-all route does not
	// intercept station endpoints.
	middleware.NewStaticHandler(log).RegisterStaticRoutes(router)

	// Create the HTTP server.
	listenAddress := cfg.ListenAddress()
	log.Info("starting server", "address", listenAddress, "log_level", cfg.Log.Level)
	server := &stdhttp.Server{
		Addr:    listenAddress,
		Handler: router,
	}
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	// Create the shutdown signals.
	shutdownSignals := make(chan os.Signal, 1)
	signal.Notify(shutdownSignals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(shutdownSignals)

	// Wait for the server to start or for the shutdown signal.
	select {
	case err := <-serverErrors:
		watchCancel()
		<-watchDone
		if errors.Is(err, stdhttp.ErrServerClosed) {
			return
		}
		log.Error("unable to start server", "error", err)
		os.Exit(1)
	case sig := <-shutdownSignals:
		log.Info("shutting down server", "signal", sig.String())

		// Stop the scanner before stopping stations so a scan cannot start
		// a station after Close has already walked the store.
		watchCancel()
		<-watchDone
		stationHandler.Close()
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			log.Error("unable to gracefully shut down server", "error", err)
			return
		}
		log.Info("server shut down")
	}
}
