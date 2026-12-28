package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/coreystevensdev/bondcalc/internal/api"
	"github.com/gin-gonic/gin"
)

// A real request is under 200 bytes, and gin decodes the whole body in memory.
const maxBody = 64 << 10

// A stalled request gives up its connection after a few seconds. An idle one has to
// outlast the two minutes Caddy keeps it for, and Go falls back to ReadTimeout when
// IdleTimeout isn't set.
func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           http.MaxBytesHandler(h, maxBody),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       3 * time.Minute,
	}
}

func main() {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())

	api.Register(r)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if err := newServer(":"+port, r).ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}
