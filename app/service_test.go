package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jmespinosa-slingr/slingr/internal/api"
)

func TestLoginAndRecordOperations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /runtime/api/auth/login":
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode login payload: %v", err)
			}
			if payload["email"] != "ada@example.com" || payload["password"] != "secret" || payload["emailImpersonatedUser"] != "grace@example.com" {
				t.Errorf("login payload = %#v", payload)
			}
			if r.Header.Get("token") != "" {
				t.Errorf("login request unexpectedly has token %q", r.Header.Get("token"))
			}
			_, _ = io.WriteString(w, `{"token":"session-token","userName":"Ada"}`)
		case "GET /runtime/api/data/projects":
			if r.Header.Get("token") != "session-token" {
				t.Errorf("records token = %q", r.Header.Get("token"))
			}
			if r.URL.Query().Get("active") != "true" || r.URL.Query().Get("owner.name") != "Ada Lovelace" {
				t.Errorf("record filters = %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `[{"id":"project-1"}]`)
		case "GET /runtime/api/data/projects/project-1":
			_, _ = io.WriteString(w, `{"id":"project-1","name":"Analytical Engine"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service := newService(api.NewClient(server.Client(), server.URL+"/runtime/api"), Config{
		AppName: "example", Env: "dev", Token: "previous-token",
	})

	auth, err := service.Login(context.Background(), "ada@example.com", "secret", "grace@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if auth.Token != "session-token" || auth.UserName != "Ada" {
		t.Fatalf("login result = %#v", auth)
	}

	service.Configure(Config{AppName: "example", Env: "dev", Token: auth.Token})
	records, err := service.GetRecords(context.Background(), "projects", map[string]any{
		"active": true, "owner.name": "Ada Lovelace",
	})
	if err != nil || string(records) != `[{"id":"project-1"}]` {
		t.Fatalf("GetRecords() = %s, %v", records, err)
	}
	record, err := service.GetRecord(context.Background(), "projects", "project-1")
	if err != nil || string(record) != `{"id":"project-1","name":"Analytical Engine"}` {
		t.Fatalf("GetRecord() = %s, %v", record, err)
	}
}

func TestDeleteRecordsWaitsForJob(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "DELETE /runtime/api/data/projects":
			if r.URL.Query().Get("status") != "archived" || r.URL.Query().Get("_async") != "true" {
				t.Errorf("delete query = %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"jobId":"delete-1"}`)
		case "GET /runtime/api/status/jobs/delete-1":
			_, _ = io.WriteString(w, `{"id":"delete-1","status":"FINISHED","results":{"deleted":3}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service := newService(api.NewClient(server.Client(), server.URL+"/runtime/api"), Config{
		AppName: "example", Env: "prod", Token: "session-token",
	})
	result, err := service.DeleteRecords(context.Background(), "projects", map[string]any{"status": "archived"})
	if err != nil {
		t.Fatal(err)
	}
	if string(result) != `{"id":"delete-1","status":"FINISHED","results":{"deleted":3}}` {
		t.Fatalf("DeleteRecords() = %s", result)
	}
}

func TestAuthenticatedOperationRequiresTokenBeforeTransport(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer server.Close()

	service := newService(api.NewClient(server.Client(), server.URL), Config{AppName: "example", Env: "dev"})
	if _, err := service.GetRecord(context.Background(), "projects", "project-1"); err == nil {
		t.Fatal("GetRecord succeeded without a token")
	}
	if requests != 0 {
		t.Fatalf("transport received %d requests without a token", requests)
	}
}
