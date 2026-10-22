package cli

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/espinosajuanma/slingr/internal/api"
)

func TestCLIIntegrationWithMockServer(t *testing.T) {
	const (
		basePath  = "/runtime/api"
		token     = "integration-token"
		csvData   = "name\nAda\n"
		fileBytes = "mock file contents"
	)

	inputPath := filepath.Join(t.TempDir(), "import.csv")
	if err := os.WriteFile(inputPath, []byte(csvData), 0600); err != nil {
		t.Fatal(err)
	}
	exportPath := filepath.Join(t.TempDir(), "export.csv")
	uploadPath := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(uploadPath, []byte(fileBytes), 0600); err != nil {
		t.Fatal(err)
	}
	downloadPath := filepath.Join(t.TempDir(), "download.txt")
	recordDownloadPath := filepath.Join(t.TempDir(), "record-download.txt")

	requests := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		requests[key]++
		if r.URL.Path != basePath+"/auth/login" && r.Header.Get("token") != token {
			t.Errorf("%s token = %q, want %q", key, r.Header.Get("token"), token)
		}

		switch key {
		case "POST " + basePath + "/auth/login":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode login payload: %v", err)
			}
			if payload["email"] != "ada@example.com" || payload["password"] != "secret" {
				t.Errorf("login payload = %#v", payload)
			}
			writeIntegrationJSON(w, `{"token":"`+token+`","userName":"Ada"}`)
		case "GET " + basePath + "/users/current":
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("whoami content type = %q", r.Header.Get("Content-Type"))
			}
			writeIntegrationJSON(w, `{"id":"user-1","email":"ada@example.com"}`)
		case "GET " + basePath + "/data/companies":
			if r.URL.Query().Get("type") != "a" || r.URL.Query().Get("active") != "true" {
				t.Errorf("query parameters = %s", r.URL.RawQuery)
			}
			writeIntegrationJSON(w, `[{"id":"company-1"}]`)
		case "PUT " + basePath + "/data/companies/aggregate":
			var operations []map[string]any
			if err := json.NewDecoder(r.Body).Decode(&operations); err != nil || len(operations) != 1 || operations[0]["count"] != "total" {
				t.Errorf("aggregate payload = %#v, error = %v", operations, err)
			}
			writeIntegrationJSON(w, `[{"total":1}]`)
		case "GET " + basePath + "/data/companies/company-1":
			writeIntegrationJSON(w, `{"id":"company-1","name":"Acme","address":{"city":"Buenos Aires"}}`)
		case "POST " + basePath + "/data/companies":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["name"] != "Acme" {
				t.Errorf("create payload = %#v, error = %v", payload, err)
			}
			writeIntegrationJSON(w, `{"id":"created-company"}`)
		case "PUT " + basePath + "/data/companies/company-1":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode edit payload: %v", err)
			}
			address, _ := payload["address"].(map[string]any)
			if payload["name"] != "Acme" || address["city"] != "Rosario" {
				t.Errorf("edit payload did not retain and update fields: %#v", payload)
			}
			writeIntegrationJSON(w, `{"updated":true}`)
		case "DELETE " + basePath + "/data/companies/company-1":
			writeIntegrationJSON(w, `{"deleted":true}`)
		case "DELETE " + basePath + "/data/companies":
			if r.URL.Query().Get("region") != "south" || r.URL.Query().Get("_async") != "true" {
				t.Errorf("query delete parameters = %s", r.URL.RawQuery)
			}
			writeIntegrationJSON(w, `{"jobId":"delete-job"}`)
		case "PUT " + basePath + "/data/companies/reindex":
			writeIntegrationJSON(w, `{"jobId":"action-job"}`)
		case "PUT " + basePath + "/data/companies/company-1/approve":
			writeIntegrationJSON(w, `{"approved":true}`)
		case "GET " + basePath + "/status/jobs/delete-job", "GET " + basePath + "/status/jobs/action-job", "GET " + basePath + "/status/jobs/import-job", "GET " + basePath + "/status/jobs/export-job":
			jobID := strings.TrimPrefix(r.URL.Path, basePath+"/status/jobs/")
			writeIntegrationJSON(w, `{"id":"`+jobID+`","status":"FINISHED","results":{"fileId":"export-file","recordsImported":1,"recordsExported":1}}`)
		case "POST " + basePath + "/data/companies/import":
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data; boundary=") {
				t.Errorf("import content type = %q", r.Header.Get("Content-Type"))
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("parse import form: %v", err)
				break
			}
			checkIntegrationUpload(t, r.MultipartForm, "performValidations", "false", csvData)
			writeIntegrationJSON(w, `{"jobId":"import-job"}`)
		case "PUT " + basePath + "/data/companies/export":
			if r.URL.Query().Get("_fields") != "name,address.city" {
				t.Errorf("export parameters = %s", r.URL.RawQuery)
			}
			writeIntegrationJSON(w, `{"jobId":"export-job"}`)
		case "GET " + basePath + "/files/export-file":
			_, _ = io.WriteString(w, csvData)
		case "GET " + basePath + "/data/companies/auditLogs", "GET " + basePath + "/data/companies/company-1/auditLogs", "GET " + basePath + "/status/logs", "GET " + basePath + "/status/jobs", "GET " + basePath + "/status/jobs/job-1", "GET " + basePath + "/status/jobs/job-1/logs":
			writeIntegrationJSON(w, `{"items":[]}`)
		case "POST " + basePath + "/status/logs":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["message"] != "integration log" || payload["level"] != "INFO" {
				t.Errorf("log payload = %#v, error = %v", payload, err)
			}
			writeIntegrationJSON(w, `{"id":"log-1"}`)
		case "PUT " + basePath + "/status/jobs/job-1/stop", "PUT " + basePath + "/status/jobs/job-1/forceStop", "PUT " + basePath + "/status/jobs/job-1/cancel", "PUT " + basePath + "/status/jobs/job-1/resume":
			writeIntegrationJSON(w, `{"id":"job-1"}`)
		case "POST " + basePath + "/files":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("parse upload form: %v", err)
				break
			}
			checkIntegrationUpload(t, r.MultipartForm, "", "", fileBytes)
			writeIntegrationJSON(w, `{"fileId":"file-1"}`)
		case "GET " + basePath + "/files/file-1", "GET " + basePath + "/data/companies/company-1/files/file-2":
			_, _ = io.WriteString(w, fileBytes)
		case "POST " + basePath + "/auth/logout":
			writeIntegrationJSON(w, `{}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	store := &memoryStore{values: map[string]string{
		"app": "example", "env": "dev", "email": "ada@example.com",
	}}
	application, output := newTestApp(t, store, api.NewClient(server.Client(), server.URL+basePath), "")

	commands := [][]string{
		{"login", "secret"},
		{"token"},
		{"whoami"},
		{"query", "companies", "--type", "a", "--active", "true"},
		{"aggregate", "companies", `[{"count":"total"}]`},
		{"get", "companies", "company-1"},
		{"new", "companies", "--name", "Acme"},
		{"edit", "companies", "company-1", "--address.city", "Rosario"},
		{"remove", "companies", "company-1"},
		{"remove", "companies", "--region", "south"},
		{"action", "companies", "reindex"},
		{"action", "companies", "approve", "company-1"},
		{"import", "companies", inputPath, "--performValidations", "false"},
		{"export", "companies", exportPath, "--_fields", "name,address.city"},
		{"export", "companies", "-", "--_fields", "name,address.city"},
		{"audit", "companies", "--_size", "10"},
		{"audit", "companies", "company-1"},
		{"logs", "--period", "today"},
		{"log", "integration", "log", "--level", "INFO"},
		{"jobs", "list", "--status", "RUNNING"},
		{"jobs", "get", "job-1"},
		{"jobs", "logs", "job-1", "--level", "ERROR"},
		{"jobs", "stop", "job-1"},
		{"jobs", "force-stop", "job-1"},
		{"jobs", "cancel", "job-1"},
		{"jobs", "resume", "job-1"},
		{"upload", uploadPath},
		{"download", "file-1", downloadPath},
		{"download", "companies", "company-1", "file-2", recordDownloadPath},
		{"download", "file-1", "-"},
		{"logout"},
	}
	for _, args := range commands {
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("run %v: %v", args, err)
		}
	}

	exported, err := os.ReadFile(exportPath)
	if err != nil || string(exported) != csvData {
		t.Fatalf("export contents = %q, error = %v", exported, err)
	}
	for _, path := range []string{downloadPath, recordDownloadPath} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != fileBytes {
			t.Errorf("download %s contents = %q, error = %v", path, got, err)
		}
	}
	if _, exists := store.values["example.dev.token"]; exists {
		t.Fatal("logout left the app token in the config store")
	}
	for _, expected := range []string{`"status": "FINISHED"`, `"email": "ada@example.com"`, `"fileId": "file-1"`} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("CLI output does not contain %q", expected)
		}
	}
	if !strings.Contains(output.String(), csvData) {
		t.Error("export to standard output did not include the downloaded CSV")
	}

	expectedRequests := map[string]int{
		"POST " + basePath + "/auth/login":                           1,
		"GET " + basePath + "/users/current":                         1,
		"GET " + basePath + "/data/companies":                        1,
		"PUT " + basePath + "/data/companies/aggregate":              1,
		"GET " + basePath + "/data/companies/company-1":              2,
		"POST " + basePath + "/data/companies":                       1,
		"PUT " + basePath + "/data/companies/company-1":              1,
		"DELETE " + basePath + "/data/companies/company-1":           1,
		"DELETE " + basePath + "/data/companies":                     1,
		"PUT " + basePath + "/data/companies/reindex":                1,
		"PUT " + basePath + "/data/companies/company-1/approve":      1,
		"POST " + basePath + "/data/companies/import":                1,
		"PUT " + basePath + "/data/companies/export":                 2,
		"GET " + basePath + "/files/export-file":                     2,
		"GET " + basePath + "/status/jobs/delete-job":                1,
		"GET " + basePath + "/status/jobs/action-job":                1,
		"GET " + basePath + "/status/jobs/import-job":                1,
		"GET " + basePath + "/status/jobs/export-job":                2,
		"GET " + basePath + "/data/companies/auditLogs":              1,
		"GET " + basePath + "/data/companies/company-1/auditLogs":    1,
		"GET " + basePath + "/status/logs":                           1,
		"POST " + basePath + "/status/logs":                          1,
		"GET " + basePath + "/status/jobs":                           1,
		"GET " + basePath + "/status/jobs/job-1":                     1,
		"GET " + basePath + "/status/jobs/job-1/logs":                1,
		"PUT " + basePath + "/status/jobs/job-1/stop":                1,
		"PUT " + basePath + "/status/jobs/job-1/forceStop":           1,
		"PUT " + basePath + "/status/jobs/job-1/cancel":              1,
		"PUT " + basePath + "/status/jobs/job-1/resume":              1,
		"POST " + basePath + "/files":                                1,
		"GET " + basePath + "/files/file-1":                          2,
		"GET " + basePath + "/data/companies/company-1/files/file-2": 1,
		"POST " + basePath + "/auth/logout":                          1,
	}
	if !reflect.DeepEqual(requests, expectedRequests) {
		t.Errorf("request counts differ\n got: %#v\nwant: %#v", requests, expectedRequests)
	}
}

// writeIntegrationJSON writes a JSON response from the mock runtime server.
func writeIntegrationJSON(w http.ResponseWriter, value string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, value)
}

// checkIntegrationUpload verifies a multipart file and an optional form option.
func checkIntegrationUpload(t *testing.T, form *multipart.Form, option, optionValue, expectedContents string) {
	t.Helper()
	files := form.File["file"]
	if len(files) != 1 {
		t.Errorf("multipart file parts = %d, want 1", len(files))
		return
	}
	file, err := files[0].Open()
	if err != nil {
		t.Errorf("open multipart file: %v", err)
		return
	}
	contents, readErr := io.ReadAll(file)
	_ = file.Close()
	if readErr != nil || string(contents) != expectedContents {
		t.Errorf("multipart file contents = %q, error = %v", contents, readErr)
	}
	if option != "" {
		values := form.Value[option]
		if len(values) != 1 || values[0] != optionValue {
			t.Errorf("multipart %s = %q, want %q", option, values, optionValue)
		}
	}
}
