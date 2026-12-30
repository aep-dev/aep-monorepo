package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"time"

	"github.com/aep-dev/aep-monorepo/aepbase/pkg/aepbase"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/db"
	"github.com/aep-dev/aep-monorepo/aepbase/pkg/meta"
)

// TraceEntry records a single HTTP request/response observed by the eval server.
type TraceEntry struct {
	Timestamp  time.Time     `json:"timestamp"`
	Method     string        `json:"method"`
	Path       string        `json:"path"`
	RawQuery   string        `json:"raw_query,omitempty"`
	StatusCode int           `json:"status_code"`
	Duration   time.Duration `json:"duration_ns"`
	ReqBytes   int           `json:"req_bytes"`
	RespBytes  int           `json:"resp_bytes"`
}

// CustomMethod defines a custom method to register on an aepbase resource.
type CustomMethod struct {
	ResourceSingular string
	MethodName       string
	Config           aepbase.CustomMethodConfig
}

// StartOptions configures an EvalServer instance.
type StartOptions struct {
	Definitions   []meta.ResourceDefinition
	CustomMethods []CustomMethod
}

// EvalServer hosts an ephemeral in-memory aepbase server wrapped with a
// recording HTTP middleware so every request made by an agent (via REST,
// aepcli, or aep-mcp-server) is captured independently of the modality.
type EvalServer struct {
	URL        string
	OpenAPIURL string

	httpServer  *http.Server
	listener    net.Listener
	state       *aepbase.State
	rawHandler  http.Handler
	closeDB     func() error
	mu          sync.Mutex
	trace       []TraceEntry
	recordCalls bool
}

// Start creates and starts an ephemeral in-memory aepbase server seeded with
// the provided resource definitions (parents must precede children).
func Start(defs ...meta.ResourceDefinition) (*EvalServer, error) {
	return StartWithOptions(StartOptions{Definitions: defs})
}

// StartWithOptions creates and starts an ephemeral in-memory aepbase server
// with resource definitions and custom method registrations.
func StartWithOptions(opts StartOptions) (*EvalServer, error) {
	d, err := db.Init(":memory:")
	if err != nil {
		return nil, fmt.Errorf("init in-memory sqlite: %w", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = d.Close()
		return nil, fmt.Errorf("listen tcp: %w", err)
	}

	baseURL := "http://" + ln.Addr().String()
	state := aepbase.NewState(d, baseURL)
	rawHandler := state.Handler()

	es := &EvalServer{
		URL:         baseURL,
		OpenAPIURL:  baseURL + "/openapi.json",
		listener:    ln,
		state:       state,
		rawHandler:  rawHandler,
		closeDB:     d.Close,
		recordCalls: false,
	}

	es.httpServer = &http.Server{
		Handler: http.HandlerFunc(es.serveHTTP),
	}

	go func() {
		_ = es.httpServer.Serve(ln)
	}()

	// Seed resource definitions before enabling trace recording so setup calls
	// are not counted as agent traffic.
	for _, def := range opts.Definitions {
		if err := es.createResourceDefinition(def); err != nil {
			es.Close()
			return nil, fmt.Errorf("seed resource definition %q: %w", def.Singular, err)
		}
	}

	for _, cm := range opts.CustomMethods {
		if err := state.AddCustomMethod(cm.ResourceSingular, cm.MethodName, cm.Config); err != nil {
			es.Close()
			return nil, fmt.Errorf("register custom method %s:%s: %w", cm.ResourceSingular, cm.MethodName, err)
		}
	}

	es.SetRecording(true)
	return es, nil
}

// AddCustomMethod registers a custom method on the underlying aepbase state.
func (es *EvalServer) AddCustomMethod(resourceSingular, methodName string, cfg aepbase.CustomMethodConfig) error {
	return es.state.AddCustomMethod(resourceSingular, methodName, cfg)
}

// SetRecording toggles whether incoming HTTP requests are added to the trace.
func (es *EvalServer) SetRecording(enabled bool) {
	es.mu.Lock()
	defer es.mu.Unlock()
	es.recordCalls = enabled
}

// ResetTrace clears all recorded HTTP entries.
func (es *EvalServer) ResetTrace() {
	es.mu.Lock()
	defer es.mu.Unlock()
	es.trace = nil
}

// Trace returns a copy of all recorded HTTP requests in arrival order.
func (es *EvalServer) Trace() []TraceEntry {
	es.mu.Lock()
	defer es.mu.Unlock()
	out := make([]TraceEntry, len(es.trace))
	copy(out, es.trace)
	return out
}

// DirectGet queries the underlying aepbase handler directly without recording
// the call in the agent's HTTP trace. Used by the grader to inspect ground truth.
func (es *EvalServer) DirectGet(path string) (int, []byte, error) {
	req := httptest.NewRequest(http.MethodGet, es.URL+path, nil)
	rec := httptest.NewRecorder()
	es.rawHandler.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, body, nil
}

// DirectPost sends a POST request directly to the underlying aepbase handler
// without recording the call in the agent's HTTP trace. Used to pre-seed state.
func (es *EvalServer) DirectPost(path string, payload []byte) (int, []byte, error) {
	req := httptest.NewRequest(http.MethodPost, es.URL+path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	es.rawHandler.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, body, nil
}

// DirectPatch sends a PATCH request directly to the underlying aepbase handler
// without recording the call in the agent's HTTP trace.
func (es *EvalServer) DirectPatch(path string, payload []byte) (int, []byte, error) {
	req := httptest.NewRequest(http.MethodPatch, es.URL+path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/merge-patch+json")
	rec := httptest.NewRecorder()
	es.rawHandler.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, body, nil
}

// Close shuts down the HTTP server and closes the in-memory database.
func (es *EvalServer) Close() {
	if es.httpServer != nil {
		_ = es.httpServer.Close()
	}
	if es.closeDB != nil {
		_ = es.closeDB()
	}
}

func (es *EvalServer) createResourceDefinition(def meta.ResourceDefinition) error {
	body, err := json.Marshal(def)
	if err != nil {
		return err
	}
	id := def.ID
	if id == "" {
		id = def.Singular
	}
	u := es.URL + "/aep-resource-definitions?id=" + url.QueryEscape(id)
	resp, err := http.Post(u, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %s: %s", resp.Status, string(b))
	}
	return nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(p []byte) (int, error) {
	if sr.status == 0 {
		sr.status = http.StatusOK
	}
	n, err := sr.ResponseWriter.Write(p)
	sr.bytes += n
	return n, err
}

func (es *EvalServer) serveHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var reqBytes int
	if r.Body != nil {
		b, err := io.ReadAll(r.Body)
		if err == nil {
			reqBytes = len(b)
			r.Body = io.NopCloser(bytes.NewReader(b))
		}
	}

	sr := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	es.rawHandler.ServeHTTP(sr, r)

	es.mu.Lock()
	record := es.recordCalls
	if record {
		es.trace = append(es.trace, TraceEntry{
			Timestamp:  start,
			Method:     r.Method,
			Path:       r.URL.Path,
			RawQuery:   r.URL.RawQuery,
			StatusCode: sr.status,
			Duration:   time.Since(start),
			ReqBytes:   reqBytes,
			RespBytes:  sr.bytes,
		})
	}
	es.mu.Unlock()
}
