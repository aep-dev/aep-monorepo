package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/aep-dev/aep-monorepo/evals/internal/githubadapter"
)

func main() {
	var (
		port     = flag.Int("port", 8080, "Port to listen on")
		upstream = flag.String("upstream", "https://api.github.com", "Upstream GitHub REST API base URL")
		baseURL  = flag.String("base-url", "", "Public base URL advertised in /openapi.json (defaults to http://localhost:<port>)")
	)
	flag.Parse()

	pubURL := *baseURL
	if pubURL == "" {
		pubURL = fmt.Sprintf("http://localhost:%d", *port)
	}

	adapter := githubadapter.New(*upstream, pubURL, nil)
	addr := fmt.Sprintf(":%d", *port)
	log.Printf("GitHub AEP adapter listening on %s (upstream=%s, openapi=%s/openapi.json)", addr, *upstream, pubURL)
	if err := http.ListenAndServe(addr, adapter.Handler()); err != nil {
		log.Fatal(err)
	}
}
