package infrastructure

import (
	"net"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"
)

func NewPprofMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	mux.Handle("/debug/pprof/goroutine", pprof.Handler("goroutine"))
	mux.Handle("/debug/pprof/heap", pprof.Handler("heap"))
	mux.Handle("/debug/pprof/threadcreate", pprof.Handler("threadcreate"))
	mux.Handle("/debug/pprof/block", pprof.Handler("block"))
	mux.Handle("/debug/pprof/mutex", pprof.Handler("mutex"))
	return mux
}

func StartPprofServer(addr string) (*http.Server, error) {
	normalizedAddress, normalizeError := normalizePprofAddress(addr)
	if normalizeError != nil {
		return nil, normalizeError
	}
	if normalizedAddress == "" {
		return nil, nil
	}

	listener, listenError := net.Listen("tcp", normalizedAddress)
	if listenError != nil {
		return nil, listenError
	}

	server := &http.Server{
		Addr:              normalizedAddress,
		Handler:           NewPprofMux(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		_ = server.Serve(listener)
	}()

	return server, nil
}

func normalizePprofAddress(addr string) (string, error) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return "", nil
	}
	host, port, splitError := net.SplitHostPort(trimmed)
	if splitError != nil {
		return "", splitError
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port), nil
}
