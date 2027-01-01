package ollama

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mdabydeen/metron/llm"
)

func TestModels(t *testing.T) {
	for name, tc := range map[string]struct {
		status  int
		body    string
		want    []string
		wantErr string
	}{
		"listed":   {200, `{"models":[{"name":"a:1"},{"name":"b"}]}`, []string{"a:1", "b"}, ""},
		"refused":  {500, ``, nil, "status 500"},
		"not JSON": {200, `<html>`, nil, "decode"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/tags" {
					t.Errorf("path = %q", r.URL.Path)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			got, err := NewClient(srv.URL+"/api/chat", "m", llm.Options{}).Models(t.Context())
			if !slices.Equal(got, tc.want) || (err == nil) != (tc.wantErr == "") || err != nil && !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Models() = %v, %v", got, err)
			}
		})
	}
}

func TestModelsReportsABadOrDeadEndpoint(t *testing.T) {
	srv := httptest.NewServer(nil)
	srv.Close()
	for _, endpoint := range []string{"http://localhost/wrong", srv.URL + "/api/chat"} {
		if _, err := NewClient(endpoint, "m", llm.Options{}).Models(t.Context()); err == nil {
			t.Errorf("Models() on %s = nil error", endpoint)
		}
	}
}
