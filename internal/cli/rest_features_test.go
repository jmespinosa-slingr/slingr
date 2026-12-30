package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jmespinosa-slingr/slingr/app"
)

func featureTestApp(t *testing.T, server *httptest.Server) (*App, *memoryStore, *strings.Builder) {
	t.Helper()
	store := &memoryStore{values: map[string]string{
		"app": "example", "env": "dev", "email": "manager@example.com", "example.dev.token": "test-token",
	}}
	application, output := newTestApp(t, store, server.Client(), server.URL+"/runtime/api", "")
	return application, store, output
}

func TestEntityCommandsRejectFlagWithoutEntityName(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		http.Error(w, `{"message":"unexpected request"}`, http.StatusNotFound)
	}))
	defer server.Close()

	application, _, _ := featureTestApp(t, server)
	importPath := filepath.Join(t.TempDir(), "import.csv")
	if err := os.WriteFile(importPath, []byte("name\nAda\n"), 0600); err != nil {
		t.Fatal(err)
	}

	commands := []struct {
		args  []string
		usage string
	}{
		{[]string{"query", "--dev.tasks"}, "usage: query ENTITY [--field VALUE ...]"},
		{[]string{"q", "--dev.tasks"}, "usage: query ENTITY [--field VALUE ...]"},
		{[]string{"query", ""}, "usage: query ENTITY [--field VALUE ...]"},
		{[]string{"aggregate", "--dev.tasks", "[]"}, "usage: aggregate ENTITY JSON_OPERATIONS"},
		{[]string{"get", "--dev.tasks", "record-1"}, "usage: get ENTITY RECORD_ID"},
		{[]string{"new", "--dev.tasks"}, "usage: new ENTITY [--field VALUE ...]"},
		{[]string{"remove", "--dev.tasks", "--filter", "value"}, "usage: remove ENTITY RECORD_ID | remove ENTITY --filter VALUE ..."},
		{[]string{"edit", "--dev.tasks", "record-1"}, "usage: edit ENTITY RECORD_ID [--field VALUE ...]"},
		{[]string{"action", "--dev.tasks", "refresh"}, "usage: action ENTITY ACTION_NAME [RECORD_ID] [--field VALUE ...]"},
		{[]string{"audit", "--dev.tasks"}, "usage: audit ENTITY [RECORD_ID] [--filter VALUE ...]"},
		{[]string{"import", "--dev.tasks", importPath}, "usage: import ENTITY CSV_FILE [--option VALUE ...]"},
		{[]string{"export", "--dev.tasks", filepath.Join(t.TempDir(), "export.csv")}, "usage: export ENTITY OUTPUT_PATH [--filter VALUE ...]"},
		{[]string{"download", "--dev.tasks", "record-1", "file-1", "-"}, "usage: download FILE_ID OUTPUT_PATH | download ENTITY RECORD_ID FILE_ID OUTPUT_PATH"},
	}
	for _, command := range commands {
		err := application.Run(context.Background(), command.args)
		if err == nil || err.Error() != command.usage {
			t.Errorf("run %v error = %v, want %q", command.args, err, command.usage)
		}
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("API request count = %d, want 0", got)
	}
}

func TestImpersonatedLoginAndQueryDeleteWaitForJob(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /runtime/api/auth/login":
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			if payload["email"] != "manager@example.com" || payload["password"] != "secret" || payload["emailImpersonatedUser"] != "employee@example.com" {
				t.Errorf("login payload = %#v", payload)
			}
			io.WriteString(w, `{"token":"impersonated-token","userName":"Employee"}`)
		case "DELETE /runtime/api/data/companies":
			if r.URL.Query().Get("type") != "a" || r.URL.Query().Get("_async") != "true" {
				t.Errorf("delete query = %s", r.URL.RawQuery)
			}
			if r.Header.Get("token") != "impersonated-token" {
				t.Errorf("delete token = %q", r.Header.Get("token"))
			}
			io.WriteString(w, `{"jobId":"delete-job"}`)
		case "GET /runtime/api/status/jobs/delete-job":
			io.WriteString(w, `{"id":"delete-job","status":"FINISHED","results":{"deleted":2}}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	application, store, output := featureTestApp(t, server)
	if err := application.Run(context.Background(), []string{"login", "secret", "--impersonate", "employee@example.com"}); err != nil {
		t.Fatal(err)
	}
	if store.values["example.dev.token"] != "impersonated-token" {
		t.Fatalf("saved impersonated token = %q", store.values["example.dev.token"])
	}
	if err := application.Run(context.Background(), []string{"remove", "companies", "--type", "a"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"status": "FINISHED"`) {
		t.Fatalf("query delete did not print final job result: %q", output.String())
	}
}

func TestWaitForJobPollsUntilFinished(t *testing.T) {
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/runtime/api/status/jobs/job-1" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
			return
		}
		if polls.Add(1) == 1 {
			io.WriteString(w, `{"id":"job-1","status":"RUNNING"}`)
			return
		}
		io.WriteString(w, `{"id":"job-1","status":"FINISHED"}`)
	}))
	defer server.Close()

	application, store, _ := featureTestApp(t, server)
	application.config = cloneConfig(store.values)
	application.application.Configure(app.Config{AppName: "example", Env: "dev", Token: "test-token"})
	response, err := application.application.WaitForJob(context.Background(), "job-1")
	if err != nil {
		t.Fatal(err)
	}
	if polls.Load() != 2 || !strings.Contains(string(response), `"FINISHED"`) {
		t.Fatalf("poll count=%d, response=%s", polls.Load(), response)
	}
}

func TestActionWaitsWhenAPIReturnsJobReference(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "PUT /runtime/api/data/companies/reindex":
			io.WriteString(w, `{"jobId":"action-job"}`)
		case "GET /runtime/api/status/jobs/action-job":
			io.WriteString(w, `{"id":"action-job","status":"FINISHED"}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	application, _, output := featureTestApp(t, server)
	if err := application.Run(context.Background(), []string{"action", "companies", "reindex"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `"status": "FINISHED"`) {
		t.Fatalf("action did not print final job result: %q", output.String())
	}
}

func TestImportAndExportWaitForJobs(t *testing.T) {
	csvData := "name\nAda\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /runtime/api/data/companies/import":
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data; boundary=") {
				t.Errorf("import content type = %q", r.Header.Get("Content-Type"))
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				return
			}
			file, _, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			contents, _ := io.ReadAll(file)
			_ = file.Close()
			if string(contents) != csvData || r.FormValue("performValidations") != "false" {
				t.Errorf("import fields: file=%q performValidations=%q", contents, r.FormValue("performValidations"))
			}
			io.WriteString(w, `{"jobId":"import-job"}`)
		case "GET /runtime/api/status/jobs/import-job":
			io.WriteString(w, `{"id":"import-job","status":"FINISHED","results":{"recordsImported":1}}`)
		case "PUT /runtime/api/data/companies/export":
			if r.URL.Query().Get("type") != "b" || r.URL.Query().Get("_fields") != "name,address.state" {
				t.Errorf("export query = %s", r.URL.RawQuery)
			}
			io.WriteString(w, `{"jobId":"export-job"}`)
		case "GET /runtime/api/status/jobs/export-job":
			io.WriteString(w, `{"id":"export-job","status":"FINISHED","results":{"fileId":"export-file","recordsExported":1}}`)
		case "GET /runtime/api/files/export-file":
			io.WriteString(w, csvData)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	application, _, output := featureTestApp(t, server)
	inputPath := filepath.Join(t.TempDir(), "import.csv")
	if err := os.WriteFile(inputPath, []byte(csvData), 0600); err != nil {
		t.Fatal(err)
	}
	exportPath := filepath.Join(t.TempDir(), "export.csv")
	commands := [][]string{
		{"import", "companies", inputPath, "--performValidations", "false"},
		{"export", "companies", exportPath, "--type", "b", "--_fields", "name,address.state"},
	}
	for _, args := range commands {
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	contents, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != csvData {
		t.Fatalf("export contents = %q", contents)
	}
	if !strings.Contains(output.String(), `"recordsImported": 1`) || !strings.Contains(output.String(), `"recordsExported": 1`) {
		t.Fatalf("missing completed job results: %q", output.String())
	}
}

func TestAuditMonitoringAndJobCommands(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("token") != "test-token" {
			t.Errorf("token header = %q", r.Header.Get("token"))
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /runtime/api/data/companies/auditLogs":
			if r.URL.Query().Get("_size") != "10" || r.URL.Query().Get("eventTypes") != "CREATE,UPDATE" {
				t.Errorf("audit query = %s", r.URL.RawQuery)
			}
			io.WriteString(w, `{"items":[]}`)
		case "GET /runtime/api/data/companies/record-1/auditLogs":
			io.WriteString(w, `{"items":[]}`)
		case "GET /runtime/api/status/logs":
			if r.URL.Query().Get("period") != "today" || r.URL.Query().Get("level") != "ERROR" {
				t.Errorf("monitor logs query = %s", r.URL.RawQuery)
			}
			io.WriteString(w, `{"items":[]}`)
		case "POST /runtime/api/status/logs":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			if payload["message"] != "maintenance started" || payload["level"] != "INFO" {
				t.Errorf("create log payload = %#v", payload)
			}
			io.WriteString(w, `{"id":"log-1"}`)
		case "GET /runtime/api/status/jobs":
			if r.URL.Query().Get("status") != "RUNNING" {
				t.Errorf("jobs query = %s", r.URL.RawQuery)
			}
			io.WriteString(w, `{"items":[]}`)
		case "GET /runtime/api/status/jobs/job-1":
			io.WriteString(w, `{"id":"job-1","status":"RUNNING"}`)
		case "GET /runtime/api/status/jobs/job-1/logs":
			if r.URL.Query().Get("level") != "ERROR" {
				t.Errorf("job logs query = %s", r.URL.RawQuery)
			}
			io.WriteString(w, `{"items":[]}`)
		case "PUT /runtime/api/status/jobs/job-1/stop", "PUT /runtime/api/status/jobs/job-1/forceStop", "PUT /runtime/api/status/jobs/job-1/cancel", "PUT /runtime/api/status/jobs/job-1/resume":
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("job action content type = %q", r.Header.Get("Content-Type"))
			}
			io.WriteString(w, `{"id":"job-1"}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	application, _, _ := featureTestApp(t, server)
	commands := [][]string{
		{"audit", "companies", "--_size", "10", "--eventTypes", "CREATE,UPDATE"},
		{"audit", "companies", "record-1"},
		{"logs", "--period", "today", "--level", "ERROR"},
		{"log", "maintenance", "started", "--level", "INFO", "--additionalInfo", `{"source":"cli"}`},
		{"jobs", "list", "--status", "RUNNING"},
		{"jobs", "get", "job-1"},
		{"jobs", "logs", "job-1", "--level", "ERROR"},
		{"jobs", "stop", "job-1"},
		{"jobs", "force-stop", "job-1"},
		{"jobs", "cancel", "job-1"},
		{"jobs", "resume", "job-1"},
	}
	for _, args := range commands {
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("run %v: %v", args, err)
		}
	}
}
