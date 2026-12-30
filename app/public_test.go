package app_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	slingrapp "github.com/jmespinosa-slingr/slingr/app"
)

func TestPublicClientUsesStandardHTTPConfiguration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/runtime/api/data/orders" {
			t.Errorf("request = %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("token") != "external-token" || r.URL.Query().Get("status") != "open" {
			t.Errorf("request token/query = %q/%q", r.Header.Get("token"), r.URL.Query().Get("status"))
		}
		_, _ = io.WriteString(w, `[{"id":"order-1"}]`)
	}))
	defer server.Close()

	client := slingrapp.New(slingrapp.Options{
		AppName:    "example",
		Env:        "prod",
		Token:      "external-token",
		BaseURL:    server.URL + "/runtime/api",
		HTTPClient: server.Client(),
	})
	response, err := client.GetRecords(context.Background(), "orders", map[string]any{"status": "open"})
	if err != nil {
		t.Fatal(err)
	}
	if string(response) != `[{"id":"order-1"}]` {
		t.Fatalf("GetRecords() = %s", response)
	}
}
