package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCancelledNotificationStopsAnInFlightToolCall(t *testing.T) {
	started := make(chan struct{})
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(started)
		<-r.Context().Done() // a render that never finishes on its own
	}))
	defer daemon.Close()
	s, _ := newTestMCPServer(daemon.URL, daemon.Client())

	done := make(chan struct{})
	go func() {
		defer close(done)
		s.handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"render_preview","arguments":{"project":"p"}}}`))
	}()
	<-started
	s.handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}`))
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled tool call kept running")
	}
}

func TestInitializeAdvertisesPrompts(t *testing.T) {
	s, output := newTestMCPServer("http://127.0.0.1:0", http.DefaultClient)
	response := invokeMCP(t, s, output, rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "initialize"})
	if !strings.Contains(string(response["result"]), `"prompts"`) {
		t.Fatalf("initialize = %s", response["result"])
	}
	output.Reset()
	response = invokeMCP(t, s, output, rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("2"), Method: "prompts/list"})
	if response["error"] != nil || !strings.Contains(string(response["result"]), `"name"`) {
		t.Fatalf("prompts/list = %v", response)
	}
}
