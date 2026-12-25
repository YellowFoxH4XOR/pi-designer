package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type toolResult struct {
	Content []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Data     string `json:"data"`
		MIMEType string `json:"mimeType"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

func callTool(t *testing.T, s *server, output *bytes.Buffer, name string, args map[string]any) toolResult {
	t.Helper()
	output.Reset()
	rawArgs, _ := json.Marshal(args)
	params, _ := json.Marshal(map[string]any{"name": name, "arguments": json.RawMessage(rawArgs)})
	response := invokeMCP(t, s, output, rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("9"), Method: "tools/call", Params: params})
	var result toolResult
	if err := json.Unmarshal(response["result"], &result); err != nil {
		t.Fatalf("decode %s result: %v (%s)", name, err, response["result"])
	}
	return result
}

func TestToolSchemasDeclareTheirRequiredArguments(t *testing.T) {
	seen := map[string]bool{}
	for _, def := range toolDefinitions() {
		if seen[def.Name] {
			t.Errorf("duplicate tool %s", def.Name)
		}
		seen[def.Name] = true
		if def.Description == "" || def.Annotations == nil {
			t.Errorf("%s lacks a description or annotations", def.Name)
		}
		props := def.InputSchema["properties"].(map[string]any)
		required, _ := def.InputSchema["required"].([]string)
		for _, r := range required {
			if _, ok := props[r]; !ok {
				t.Errorf("%s requires undeclared %s", def.Name, r)
			}
		}
	}
	for _, want := range []string{"create_project", "render_preview", "get_design_system", "get_craft_guide", "get_design_reference", "restore_version"} {
		if !seen[want] {
			t.Errorf("missing tool %s", want)
		}
	}
}

func TestRenderPreviewReturnsImageAndFacts(t *testing.T) {
	var body map[string]any
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/projects/p1/render" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, `{"path":"index.html","viewport":"mobile","width":390,"height":844,"render":"/api/projects/p1/renders/1-mobile-t900.png","preview":"/preview/p1/index.html",
			"report":{"scrollWidth":420,"scrollHeight":3000,"overflowX":true,"errors":["TypeError: x"],"brokenImages":["hero.jpg"],"seeked":0},
			"image":{"mimeType":"image/jpeg","data":"AAAA"}}`)
	}))
	defer daemon.Close()
	s, output := newTestMCPServer(daemon.URL, daemon.Client())
	result := callTool(t, s, output, "render_preview", map[string]any{"project": "p1", "viewport": "mobile", "at": 900})

	if result.IsError || len(result.Content) != 2 {
		t.Fatalf("result = %+v", result)
	}
	if body["at"].(float64) != 900 || body["viewport"] != "mobile" {
		t.Fatalf("forwarded body = %v", body)
	}
	facts := result.Content[0].Text
	for _, want := range []string{"HORIZONTAL OVERFLOW: content is 420px", "TypeError: x", "hero.jpg", "no seekable animation", daemon.URL + "/preview/p1/index.html"} {
		if !strings.Contains(facts, want) {
			t.Errorf("facts missing %q:\n%s", want, facts)
		}
	}
	if img := result.Content[1]; img.Type != "image" || img.MIMEType != "image/jpeg" || img.Data != "AAAA" {
		t.Fatalf("image content = %+v", img)
	}
}

func TestUpdateProjectKeepsOmittedFields(t *testing.T) {
	var patched map[string]any
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = io.WriteString(w, `{"project":{"id":"p1","name":"Old","designSystemId":"brand","skillId":"web-prototype"}}`)
		case http.MethodPatch:
			if r.URL.Path != "/api/projects/p1" {
				t.Errorf("patch path %s", r.URL.Path)
			}
			_ = json.NewDecoder(r.Body).Decode(&patched)
			_, _ = io.WriteString(w, `{"project":{}}`)
		}
	}))
	defer daemon.Close()
	s, output := newTestMCPServer(daemon.URL, daemon.Client())
	if r := callTool(t, s, output, "update_project", map[string]any{"project": "Old", "skillId": ""}); r.IsError {
		t.Fatalf("result = %+v", r)
	}
	if patched["name"] != "Old" || patched["designSystemId"] != "brand" || patched["skillId"] != "" {
		t.Fatalf("patched = %v", patched)
	}
}

func TestDaemonErrorsSurfaceTheirMessage(t *testing.T) {
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"An agent terminal is open in this project"}`)
	}))
	defer daemon.Close()
	s, output := newTestMCPServer(daemon.URL, daemon.Client())
	r := callTool(t, s, output, "create_project", map[string]any{"name": "x"})
	if !r.IsError || r.Content[0].Text != "daemon returned 409: An agent terminal is open in this project" {
		t.Fatalf("result = %+v", r)
	}
}

func TestDesignPromptRequiresABrief(t *testing.T) {
	s, output := newTestMCPServer("", http.DefaultClient)
	params, _ := json.Marshal(map[string]any{"name": "design", "arguments": map[string]string{"brief": "A jazz festival site", "project": "jazz"}})
	response := invokeMCP(t, s, output, rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("7"), Method: "prompts/get", Params: params})
	if !strings.Contains(string(response["result"]), "A jazz festival site") || !strings.Contains(string(response["result"]), "render_preview") {
		t.Fatalf("prompt = %s", response["result"])
	}
	output.Reset()
	params, _ = json.Marshal(map[string]any{"name": "design", "arguments": map[string]string{}})
	assertRPCError(t, invokeMCP(t, s, output, rpcRequest{JSONRPC: "2.0", ID: json.RawMessage("7"), Method: "prompts/get", Params: params}), -32602)
}
