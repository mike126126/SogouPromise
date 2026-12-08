package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSummaryStreamingCompleteAndTruncated(t *testing.T) {
	for _, tc := range []struct {
		name, tail string
		valid      bool
	}{
		{"complete", "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", true},
		{"truncated", "", false},
		{"length", "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var p map[string]any
				if json.NewDecoder(r.Body).Decode(&p) != nil || p["stream"] != true || p["enable_thinking"] != false || p["model"] != "Qwen/Qwen3.5-4B" || fmt.Sprint(p["response_format"]) != "map[type:json_object]" {
					t.Error("incorrect provider options")
					w.WriteHeader(400)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"private reasoning\"}}]}\n\n")
				for _, s := range []string{`{"overview":`, `[]}`} {
					data, _ := json.Marshal(s)
					fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%s}}]}\n\n", data)
					w.(http.Flusher).Flush()
				}
				fmt.Fprint(w, tc.tail)
			}))
			defer server.Close()
			c := siliconClient{chatModel: "Qwen/Qwen3.5-4B", base: server.URL, http: server.Client()}
			got, e := c.chatSummary(context.Background(), "test", "test")
			if tc.valid {
				if e != nil || got != `{"overview":[]}` || strings.Contains(got, "reasoning") {
					t.Fatalf("bad complete stream: %q %v", got, e)
				}
			} else if e == nil || got != "" {
				t.Fatal("truncated response accepted")
			}
		})
	}
}

func TestSummaryRescueUsesPlainStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		if json.NewDecoder(r.Body).Decode(&p) != nil || p["stream"] != true || p["enable_thinking"] != false || p["response_format"] != nil {
			t.Error("recovery stream still forces JSON")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"NONE\"}}]}\n\ndata: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	c := siliconClient{chatModel: "Qwen/Qwen3.5-4B", base: server.URL, http: server.Client()}
	if v, e := c.chatSummaryText(context.Background(), "test", "test"); e != nil || v != "NONE" {
		t.Fatalf("invalid plain stream %q %v", v, e)
	}
}
