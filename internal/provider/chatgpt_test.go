package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatGPTPlanRequestUsesCatalogAndSupportedResponseBody(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-plan-token" {
			t.Error("the selected OAuth access token was not used")
		}
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"models":[{"slug":"visible-model","display_name":"Visible","visibility":"list"},{"slug":"hidden","visibility":"hide"}]}`)
		case "/v1/responses":
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if string(body["model"]) != `"visible-model"` || string(body["store"]) != "false" ||
				string(body["stream"]) != "true" || len(body["input"]) == 0 || body["input"][0] != '[' ||
				body["max_output_tokens"] != nil || body["previous_response_id"] != nil {
				t.Errorf("unsupported plan request body: %v", body)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hola\"}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_test\"}}\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	const token = "synthetic-plan-token"
	base := server.URL + "/v1/"
	models, err := listChatGPTModels(t.Context(), base, token, server.Client())
	if err != nil || len(models) != 1 || models[0].Slug != "visible-model" {
		t.Fatalf("catalog: %+v, %v", models, err)
	}
	source := newOpenAI(base, token, models[0].Slug, server.Client())
	source.plan = true
	var response strings.Builder
	for event := range source.Stream(t.Context(), []Message{{Role: "user", Text: "hola"}}) {
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		response.WriteString(event.Text)
	}
	if response.String() != "hola" {
		t.Fatalf("unexpected response %q", response.String())
	}
}

func TestChatGPTAdmissionErrorsPreserveSafeDiagnostics(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-Id", "req_test")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"detail":"synthetic-secret-that-must-not-be-logged"}`)
	}))
	defer server.Close()
	_, err := listChatGPTModels(t.Context(), server.URL+"/", "synthetic-plan-token", server.Client())
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") || !strings.Contains(err.Error(), "req_test") ||
		!strings.Contains(err.Error(), "respuesta de admisión") || strings.Contains(err.Error(), "synthetic-secret") {
		t.Fatalf("unexpected diagnostic: %v", err)
	}
	source := newOpenAI(server.URL+"/", "synthetic-plan-token", "test-model", server.Client())
	source.plan = true
	for event := range source.Stream(t.Context(), []Message{{Role: "user", Text: "hola"}}) {
		if event.Err == nil || event.Err.Error() != err.Error() {
			t.Fatalf("stream admission diagnostic differs: %v", event.Err)
		}
	}
	if quota := chatGPTError(429, "subscription_sharing_usage_limit_exceeded", "", "").Error(); !strings.Contains(quota, "https://chatgpt.com/settings/usage") {
		t.Fatal("quota diagnostic does not direct the user to ChatGPT usage")
	}
}
