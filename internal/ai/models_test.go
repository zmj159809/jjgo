package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestListModels(t *testing.T) {
	for _, protocol := range []string{ProtocolOpenAICompat, ProtocolAnthropic} {
		t.Run(protocol, func(t *testing.T) {
			const key = "synthetic-review-only"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/Gateway/v1/models" || r.ContentLength != 0 {
					t.Error("unexpected model request")
				}
				if protocol == ProtocolAnthropic {
					if r.Header.Get("x-api-key") != key || r.Header.Get("anthropic-version") != AnthropicVersion || r.Header.Get("Authorization") != "" {
						t.Error("bad Anthropic headers")
					}
				} else if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("x-api-key") != "" {
					t.Error("bad OpenAI headers")
				}
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Query().Get("after_id") == "z" {
					io.WriteString(w, `{"data":[{"id":"b"}]}`)
					return
				}
				io.WriteString(w, `{"data":[{"id":"z"},{"id":"a"},{"id":"a"},{"id":"synthetic-review-only"}],"has_more":true,"last_id":"z"}`)
			}))
			defer srv.Close()
			suffix, _ := ProtocolEndpointSuffix(protocol)
			models, err := ListModels(context.Background(), ClientConfig{Protocol: protocol, BaseURL: srv.URL + "/Gateway/v1" + suffix, APIKey: key})
			want := []string{"a", "z"}
			if protocol == ProtocolAnthropic {
				want = []string{"a", "b", "z"}
			}
			if err != nil || !slices.Equal(models, want) {
				t.Fatalf("model list mismatch: %v", err)
			}
		})
	}
}

func TestListModelsRejectsRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Error("followed redirect")
		}
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer srv.Close()
	_, err := ListModels(context.Background(), ClientConfig{Protocol: ProtocolOpenAICompat, BaseURL: srv.URL + "/v1", AllowKeyless: true})
	if !errors.Is(err, ErrRedirect) {
		t.Fatalf("redirect error: %v", err)
	}
}
