// Package main is the goradio HTTP server entrypoint.
package main

import (
	"context"
	"errors"
	"fmt"
	stdhttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jgilman1337/goradio/internal/args"
	httpserver "github.com/jgilman1337/goradio/internal/http"
	"github.com/jgilman1337/goradio/internal/http/middleware"
	"github.com/jgilman1337/goradio/internal/http/stations"
	stationhttp "github.com/jgilman1337/goradio/internal/http/stations/station"
	"github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/station"
)

// main discovers stations, serves HTTP, and shuts down on SIGINT/SIGTERM.
func main() {
	// Get the default logger.
	log := logger.Get()

	// Perform argparsing.
	opts, err := args.Parse()
	if err != nil {
		log.Error("unable to parse command-line options", "error", err)
		os.Exit(2)
	}
	if opts == nil {
		return
	}

	if err := logger.Configure(opts.LogLevel); err != nil {
		log.Error("invalid log level", "level", opts.LogLevel, "error", err)
		os.Exit(2)
	}
	log = logger.Get()

	// Discover the stations to be served.
	if err := station.DiscoverStations(opts.StationsRoot); err != nil {
		log.Error("unable to discover stations", "root", opts.StationsRoot, "error", err)
		os.Exit(1)
	}
	log.Info("stations discovered", "root", opts.StationsRoot, "count", station.NewStore().Len())

	// Create the Chi router.
	router := chi.NewRouter()

	// Add middlewares.
	router.Use(middleware.AccessLogger)
	router.Use(middleware.CORS)

	// Create the handlers for station listings and individual stations.
	stationStore := station.NewStore()
	stationsHandler := stations.New(stationStore)
	stationHandler := stationhttp.New(stationStore, log)

	// Register station routes through their respective handlers.
	stationsHandler.RegisterRoutes(router)
	stationHandler.RegisterRoutes(router)
	// Expose the authoritative server version to the player and other clients.
	router.Get(httpserver.VersionPath, httpserver.ServeVersion)

	// Register public assets after API routes so the catch-all route does not
	// intercept station endpoints.
	middleware.NewStaticHandler(log).RegisterStaticRoutes(router)

	// Create the HTTP server.
	listenAddress := fmt.Sprintf("%s:%d", opts.ListenAddr, opts.ListenPort)
	log.Info("starting server", "address", listenAddress, "log_level", opts.LogLevel)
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
		if errors.Is(err, stdhttp.ErrServerClosed) {
			return
		}
		log.Error("unable to start server", "error", err)
		os.Exit(1)
	case sig := <-shutdownSignals:
		log.Info("shutting down server", "signal", sig.String())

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
