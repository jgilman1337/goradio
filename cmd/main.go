package main

import (
	"fmt"
	stdhttp "net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/jgilman1337/goradio/internal/http"
	"github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/station"
)

func main() {
	// Get the default logger.
	log := logger.Get()

	// Perform argparsing.
	opts, err := parseOptions()
	if err != nil {
		log.Error("unable to parse command-line options", "error", err)
		os.Exit(2)
	}
	if opts == nil {
		return
	}

	// Discover the stations to be served.
	if err := station.DiscoverStations(opts.StationsRoot); err != nil {
		log.Error("unable to discover stations", "root", opts.StationsRoot, "error", err)
		os.Exit(1)
	}
	log.Info("stations discovered", "root", opts.StationsRoot, "count", station.NewStore().Len())

	// Create the Chi router.
	router := chi.NewRouter()

	//Add CORS (permissive)
	// Set up CORS middleware
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "HEAD", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Content-Type", "Icy-MetaData", "Origin", "X-Requested-With"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	//Create the station handler.
	stationHandler := http.NewStationHandler(station.NewStore(), log)

	//Add the station handler to the router.
	router.Mount(http.StationHandlerPath, stationHandler.Router())

	//Start the server.
	listenAddress := fmt.Sprintf("%s:%d", opts.ListenAddr, opts.ListenPort)
	log.Info("starting server", "address", listenAddress, "log_level", opts.LogLevel)
	if err := stdhttp.ListenAndServe(listenAddress, router); err != nil {
		log.Error("unable to start server", "error", err)
		os.Exit(1)
	}
}
