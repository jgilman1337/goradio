package main

import (
	"crypto/rand"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/station"
	_ "github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/stream"
)

const (
	// bitrateKbps is the advertised MP3 bitrate for the demo stream.
	bitrateKbps = 128
)

var (
	// httpHeaders are cache and content headers sent on /stream.
	httpHeaders = map[string]string{
		"Content-Type": "audio/mpeg", //This header is the most important of all

		"Server":        "goradio 1.0.0-indev",
		"Connection":    "Close",
		"Cache-Control": "no-cache, no-store",
		"Expires":       "0",
		"Pragma":        "no-cache",
	}

	// icyHeaders are Icecast-style metadata headers for the demo stream.
	icyHeaders = map[string]string{
		"icy-index-metadata":           "1",
		"icy-version":                  "2",
		"icy-logo":                     "https://upload.wikimedia.org/wikipedia/en/7/7d/Lenna_%28test_image%29.png",
		"icy-country-code":             "us",
		"icy-country-subdivision-code": "mi",
		"icy-language-codes":           "en",
		"icy-geo-lat-long":             "42.433756,-83.9947635",
		"icy-br":                       "128",
		"ice-audio-info":               "bitrate=128;channels=2;samplerate=44100",
		"icy-description":              "Testing metadata for IceCast compatibility",
		"icy-genre":                    "world",
		"icy-name":                     "Goradio PoC",
		"icy-pub":                      "0",
		"icy-url":                      "https://example.com",
	}
)

// Rand returns a cryptographically random integer in [0, max).
func Rand(max int) int {
	rnd, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		panic(err)
	}
	return int(rnd.Int64())
}

// main serves a single-station MP3 demo on port 9999.
func main() {
	// The demo has one station, so all listeners share one playhead.
	// Playback freezes as soon as the last listener leaves and logs after
	// five seconds of inactivity.
	// Enable debug output so playhead listener and position transitions are
	// visible while exercising the demo.
	config := player.DefaultConfig()
	config.Logger = logger.Get()
	stations := station.NewStore()
	demoStation := station.NewStationBuilderWithID("demo").
		WithPlayheadConfig(config).
		Build()
	stations.Add(demoStation)
	playhead := demoStation.Playhead
	headers := make(map[string]string, len(httpHeaders)+len(icyHeaders))
	for key, value := range httpHeaders {
		headers[key] = value
	}
	for key, value := range icyHeaders {
		headers[key] = value
	}
	httpStream := stream.NewHTTPStream(stream.HTTPConfig{
		BitrateKbps:   bitrateKbps,
		ChunkDuration: time.Second,
		QueueDuration: 5 * time.Second,
		Headers:       headers,
	})

	cwd, _ := os.Getwd()
	fmt.Printf("working directory: %s\n", cwd)

	//Setup Chi
	r := chi.NewRouter()

	//Add CORS (permissive)
	// Set up CORS middleware
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "HEAD", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Content-Type", "Icy-MetaData", "Origin", "X-Requested-With"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	//Add the stream route to Chi
	r.Get("/stream", func(w http.ResponseWriter, r *http.Request) {
		playhead.AddListener()
		defer playhead.RemoveListener()
		httpStream.ServeHTTP(w, r)
	})

	//Setup the worker that will "play" the music
	go func() {
		//Define paths and pick a starting index
		paths := []string{
			"atvaziavau_pas_tave.mp3",
			"barbora.mp3",
			"baronu_trio.mp3",
			"barsbars.mp3",
			"jonas.mp3",
			"kelnes.mp3",
			"pamyleti.mp3",
			"pimpeliuks.mp3",
			"pirdukai.mp3",
			"porcija_sratu.mp3",
		}

		//Define a function used to open a new file
		var file *os.File
		openFunc := func(file **os.File) {
			// Close the current file if one is already open
			if *file != nil {
				err := (*file).Close()
				if err != nil {
					panic(fmt.Sprintf("failed to close existing file: %s", err))
				}
				*file = nil
			}

			//Pick a winner and open the file
			path := "./demo/data/" + paths[Rand(len(paths))]
			fmt.Println("Now playing " + path)
			f, err := os.Open(path)
			if err != nil {
				panic(err)
			}
			// Selecting a file starts a fresh logical song. Duration metadata
			// is not loaded by this demo, so zero means unknown.
			playhead.Rewind(0)
			*file = f //Replace the file pointer with this new one only if the open operation was successful
		}
		openFunc(&file)
		defer file.Close()

		//Setup a read buffer and start looping
		buffer := make([]byte, httpStream.ChunkSize())
		for {
			// Wait for at least one connected listener before consuming audio.
			// This lets the playhead control whether the demo is playing.
			if !playhead.Playing() {
				time.Sleep(100 * time.Millisecond)
				continue
			}

			//Fill the data buffer by reading n bytes
			n, err := file.Read(buffer)
			if n < len(buffer) {
				fmt.Printf("last chunk; read %d bytes into %d sized buffer\n", n, len(buffer))
			}

			//If the reader is at the end or has not filled the buffer, then select a new file to fill the buffer
			if err == io.EOF || n < len(buffer) {
				remainingBuffer := buffer[n:] //Unpopulated buffer contents

				//Fill the remaining buffer with data from the next song(s)
				//Usually, this loop will run once, unless the next song was too short
				for len(remainingBuffer) > 0 {
					//Open a new file and read it into the remaining segment of the buffer
					openFunc(&file)
					bytesRead, err := file.Read(remainingBuffer)
					if err != nil && err != io.EOF {
						panic(err)
					}
					remainingBuffer = remainingBuffer[bytesRead:]

					//This condition is usually not possible; random selection occurs with `openFunc` so there's always a supply of data
					if bytesRead == 0 {
						panic("All files are empty or unreadable")
					}
				}
				n = len(buffer) // We've now filled the entire buffer or read as much as possible
			} else if err != nil {
				panic(err)
			}

			// HTTPStream copies this reusable buffer into each client's
			// bounded queue and disconnects clients that cannot keep up.
			httpStream.Publish(buffer[:n])

			//Cap the speed of execution to once per second to match the bitrate
			time.Sleep(1 * time.Second)
		}
	}()

	port := 9999
	fmt.Printf("Listening on port %d\n", port)
	http.ListenAndServe(fmt.Sprintf(":%d", port), r)
}
