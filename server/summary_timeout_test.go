package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProviderResponseTimeoutClassification(t *testing.T) {
	var timeout *providerResponseTimeout
	for _, e := range []error{
		classifyProviderNetworkError(false, context.DeadlineExceeded),
		classifyProviderNetworkError(true, context.Canceled),
		classifyProviderNetworkError(true, errors.New("connection reset")),
	} {
		if errors.As(e, &timeout) || e.Error() != "ai_network_error" {
			t.Fatal("ordinary network error misclassified")
		}
	}
	for _, bodyTimeout := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			if bodyTimeout {
				w.WriteHeader(200)
				w.(http.Flusher).Flush()
			}
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
		}))
		c := &siliconClient{base: server.URL, http: &http.Client{Timeout: 100 * time.Millisecond}}
		var out any
		e := c.call(context.Background(), "/chat/completions", "application/json", bytes.NewReader([]byte("{}")), 2, &out)
		server.Close()
		if !errors.As(e, &timeout) || e.Error() != "ai_network_error" {
			t.Fatalf("response timeout not typed: %v", e)
		}
	}
}
