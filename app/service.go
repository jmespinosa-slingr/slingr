package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jmespinosa-slingr/slingr/internal/api"
)

const jobPollInterval = 500 * time.Millisecond

// transport sends one request to the Slingr runtime API.
type transport interface {
	Do(context.Context, api.Request) ([]byte, error)
}

// Config identifies the runtime and credentials used by Service.
type Config struct {
	AppName string
	Env     string
	Token   string
}

// Options configures the runtime target and HTTP connection for a Service.
type Options struct {
	AppName    string
	Env        string
	Token      string
	BaseURL    string
	HTTPClient *http.Client
}

// Service exposes operations on a Slingr application through the runtime API.
// It owns API paths, request details, and multi-request API workflows; callers
// provide operation parameters and handle presentation and local I/O.
type Service struct {
	transport transport
	config    Config
}

// AuthResult contains the session details returned by Login.
type AuthResult struct {
	Token    string `json:"token"`
	UserName string `json:"userName"`
}

// ExportResult contains the completed export job and its downloaded file.
type ExportResult struct {
	Job      []byte
	FileData []byte
}

// New creates a Slingr application service. The HTTP client and base URL are
// optional; nil and empty values use the standard HTTP client and Slingr URLs.
func New(options Options) *Service {
	return newService(api.NewClient(options.HTTPClient, options.BaseURL), Config{
		AppName: options.AppName, Env: options.Env, Token: options.Token,
	})
}

func newService(transport transport, config Config) *Service {
	return &Service{transport: transport, config: config}
}

// Configure updates the runtime target and token used by subsequent operations.
func (s *Service) Configure(config Config) {
	s.config = config
}

// Login authenticates a user and returns the token and user name from Slingr.
func (s *Service) Login(ctx context.Context, email, password, impersonatedEmail string) (AuthResult, error) {
	payload := map[string]any{"email": email, "password": password}
	if impersonatedEmail != "" {
		payload["emailImpersonatedUser"] = impersonatedEmail
	}
	response, err := s.request(ctx, http.MethodPost, "/auth/login", payload, nil, "", "", false)
	if err != nil {
		return AuthResult{}, err
	}
	var result AuthResult
	if err := json.Unmarshal(response, &result); err != nil {
		return AuthResult{}, fmt.Errorf("decode login response: %w", err)
	}
	if result.Token == "" {
		return AuthResult{}, errors.New("login response did not contain a token")
	}
	return result, nil
}

// Logout ends the current authenticated session.
func (s *Service) Logout(ctx context.Context) ([]byte, error) {
	return s.request(ctx, http.MethodPost, "/auth/logout", nil, nil, "", "", true)
}

// CurrentUser retrieves the user associated with the current token.
func (s *Service) CurrentUser(ctx context.Context) ([]byte, error) {
	return s.request(ctx, http.MethodGet, "/users/current", nil, nil, "application/json", "application/json", true)
}

// GetRecords queries an entity using the supplied query fields.
func (s *Service) GetRecords(ctx context.Context, entity string, filters map[string]any) ([]byte, error) {
	path := "/data/" + url.PathEscape(entity) + encodeQuery(filters)
	return s.request(ctx, http.MethodGet, path, nil, nil, "", "", true)
}

// AggregateRecords runs the ordered aggregation operations for an entity.
func (s *Service) AggregateRecords(ctx context.Context, entity string, operations []any) ([]byte, error) {
	return s.request(ctx, http.MethodPut, "/data/"+url.PathEscape(entity)+"/aggregate", operations, nil, "", "", true)
}

// GetRecord retrieves one record by entity and record ID.
func (s *Service) GetRecord(ctx context.Context, entity, recordID string) ([]byte, error) {
	path := "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(recordID)
	return s.request(ctx, http.MethodGet, path, nil, nil, "", "", true)
}

// CreateRecord creates a record from the supplied object.
func (s *Service) CreateRecord(ctx context.Context, entity string, record map[string]any) ([]byte, error) {
	return s.request(ctx, http.MethodPost, "/data/"+url.PathEscape(entity), record, nil, "", "", true)
}

// UpdateRecord retrieves a record, recursively merges changes, and updates it.
func (s *Service) UpdateRecord(ctx context.Context, entity, recordID string, changes map[string]any) ([]byte, error) {
	path := "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(recordID)
	currentBody, err := s.request(ctx, http.MethodGet, path, nil, nil, "", "", true)
	if err != nil {
		return nil, err
	}
	var current map[string]any
	if err := json.Unmarshal(currentBody, &current); err != nil {
		return nil, fmt.Errorf("decode existing record: %w", err)
	}
	if current == nil {
		return nil, errors.New("existing record response must be a JSON object")
	}
	mergeMaps(current, changes)
	return s.request(ctx, http.MethodPut, path, current, nil, "", "", true)
}

// DeleteRecord deletes one record by entity and record ID.
func (s *Service) DeleteRecord(ctx context.Context, entity, recordID string) ([]byte, error) {
	path := "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(recordID)
	return s.request(ctx, http.MethodDelete, path, nil, nil, "", "", true)
}

// DeleteRecords deletes records matching filters and waits for the job result.
func (s *Service) DeleteRecords(ctx context.Context, entity string, filters map[string]any) ([]byte, error) {
	query := make(map[string]any, len(filters)+1)
	for key, value := range filters {
		query[key] = value
	}
	query["_async"] = true
	response, err := s.request(ctx, http.MethodDelete, "/data/"+url.PathEscape(entity)+encodeQuery(query), nil, nil, "", "", true)
	if err != nil {
		return nil, err
	}
	return s.waitForJobResponse(ctx, response)
}

// RunAction invokes an entity or record action and waits if it starts a job.
func (s *Service) RunAction(ctx context.Context, entity, action, recordID string, payload map[string]any) ([]byte, error) {
	path := "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(action)
	if recordID != "" {
		path = "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(recordID) + "/" + url.PathEscape(action)
	}
	response, err := s.request(ctx, http.MethodPut, path, payload, nil, "", "", true)
	if err != nil {
		return nil, err
	}
	return s.waitForJobIfPresent(ctx, response)
}

// AuditLogs queries the audit history of an entity or a specific record.
func (s *Service) AuditLogs(ctx context.Context, entity, recordID string, filters map[string]any) ([]byte, error) {
	path := "/data/" + url.PathEscape(entity)
	if recordID == "" {
		path += "/auditLogs"
	} else {
		path += "/" + url.PathEscape(recordID) + "/auditLogs"
	}
	return s.request(ctx, http.MethodGet, path+encodeQuery(filters), nil, nil, "", "", true)
}

// GetLogs queries monitoring logs.
func (s *Service) GetLogs(ctx context.Context, filters map[string]any) ([]byte, error) {
	return s.request(ctx, http.MethodGet, "/status/logs"+encodeQuery(filters), nil, nil, "", "", true)
}

// CreateLog writes a monitoring log entry.
func (s *Service) CreateLog(ctx context.Context, payload map[string]any) ([]byte, error) {
	return s.request(ctx, http.MethodPost, "/status/logs", payload, nil, "application/json", "application/json", true)
}

// ListJobs retrieves jobs matching the supplied filters.
func (s *Service) ListJobs(ctx context.Context, filters map[string]any) ([]byte, error) {
	return s.request(ctx, http.MethodGet, "/status/jobs"+encodeQuery(filters), nil, nil, "", "", true)
}

// GetJob retrieves one job by ID.
func (s *Service) GetJob(ctx context.Context, jobID string) ([]byte, error) {
	return s.request(ctx, http.MethodGet, "/status/jobs/"+url.PathEscape(jobID), nil, nil, "", "", true)
}

// GetJobLogs retrieves logs for one job.
func (s *Service) GetJobLogs(ctx context.Context, jobID string, filters map[string]any) ([]byte, error) {
	path := "/status/jobs/" + url.PathEscape(jobID) + "/logs" + encodeQuery(filters)
	return s.request(ctx, http.MethodGet, path, nil, nil, "", "", true)
}

// ControlJob sends a stop, force-stop, cancel, or resume operation.
func (s *Service) ControlJob(ctx context.Context, jobID, operation string) ([]byte, error) {
	if operation == "force-stop" {
		operation = "forceStop"
	}
	path := "/status/jobs/" + url.PathEscape(jobID) + "/" + url.PathEscape(operation)
	return s.request(ctx, http.MethodPut, path, nil, nil, "application/json", "application/json", true)
}

// UploadFile uploads a named file using multipart form data.
func (s *Service) UploadFile(ctx context.Context, name string, content io.Reader) ([]byte, error) {
	body, contentType, err := multipartBody(name, content, nil)
	if err != nil {
		return nil, err
	}
	return s.request(ctx, http.MethodPost, "/files", nil, body, contentType, "application/json", true)
}

// ImportRecords uploads a CSV file, starts an import, and waits for completion.
func (s *Service) ImportRecords(ctx context.Context, entity, name string, content io.Reader, options map[string]any) ([]byte, error) {
	body, contentType, err := multipartBody(name, content, options)
	if err != nil {
		return nil, err
	}
	path := "/data/" + url.PathEscape(entity) + "/import"
	response, err := s.request(ctx, http.MethodPost, path, nil, body, contentType, "application/json", true)
	if err != nil {
		return nil, err
	}
	return s.waitForJobResponse(ctx, response)
}

// ExportRecords starts an export, waits for completion, and downloads its file.
func (s *Service) ExportRecords(ctx context.Context, entity string, filters map[string]any) (ExportResult, error) {
	path := "/data/" + url.PathEscape(entity) + "/export" + encodeQuery(filters)
	response, err := s.request(ctx, http.MethodPut, path, nil, nil, "application/json", "application/json", true)
	if err != nil {
		return ExportResult{}, err
	}
	completed, err := s.waitForJobResponse(ctx, response)
	if err != nil {
		return ExportResult{}, err
	}
	var job struct {
		Results struct {
			FileID string `json:"fileId"`
		} `json:"results"`
	}
	if err := json.Unmarshal(completed, &job); err != nil {
		return ExportResult{}, fmt.Errorf("decode export job result: %w", err)
	}
	if job.Results.FileID == "" {
		return ExportResult{}, errors.New("completed export job did not contain results.fileId")
	}
	data, err := s.GetFile(ctx, job.Results.FileID)
	if err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Job: completed, FileData: data}, nil
}

// GetFile downloads an uploaded file by ID.
func (s *Service) GetFile(ctx context.Context, fileID string) ([]byte, error) {
	return s.request(ctx, http.MethodGet, "/files/"+url.PathEscape(fileID), nil, nil, "", "*/*", true)
}

// GetRecordFile downloads a file associated with a record.
func (s *Service) GetRecordFile(ctx context.Context, entity, recordID, fileID string) ([]byte, error) {
	path := "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(recordID) + "/files/" + url.PathEscape(fileID)
	return s.request(ctx, http.MethodGet, path, nil, nil, "", "*/*", true)
}

func (s *Service) request(ctx context.Context, method, path string, payload any, body io.Reader, contentType, accept string, authenticated bool) ([]byte, error) {
	if strings.TrimSpace(s.config.AppName) == "" {
		return nil, errors.New("missing app")
	}
	if strings.TrimSpace(s.config.Env) == "" {
		return nil, errors.New("missing env")
	}
	if s.config.Env != "dev" && s.config.Env != "staging" && s.config.Env != "prod" {
		return nil, fmt.Errorf("invalid env %q: expected dev, staging, or prod", s.config.Env)
	}
	if authenticated && s.config.Token == "" {
		return nil, fmt.Errorf("no token for %s-%s; run login", s.config.AppName, s.config.Env)
	}
	token := s.config.Token
	if !authenticated {
		token = ""
	}
	return s.transport.Do(ctx, api.Request{
		AppName:     s.config.AppName,
		Env:         s.config.Env,
		Method:      method,
		Path:        path,
		Payload:     payload,
		Body:        body,
		ContentType: contentType,
		Accept:      accept,
		Token:       token,
	})
}

func (s *Service) waitForJobResponse(ctx context.Context, response []byte) ([]byte, error) {
	var reference struct {
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal(response, &reference); err != nil {
		return nil, fmt.Errorf("decode job reference: %w", err)
	}
	if reference.JobID == "" {
		return nil, errors.New("API response did not contain a jobId")
	}
	return s.WaitForJob(ctx, reference.JobID)
}

func (s *Service) waitForJobIfPresent(ctx context.Context, response []byte) ([]byte, error) {
	var reference struct {
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal(response, &reference); err != nil || reference.JobID == "" {
		return response, nil
	}
	return s.WaitForJob(ctx, reference.JobID)
}

// WaitForJob polls a background job until it completes or reaches a terminal error.
func (s *Service) WaitForJob(ctx context.Context, jobID string) ([]byte, error) {
	ticker := time.NewTicker(jobPollInterval)
	defer ticker.Stop()
	for {
		response, err := s.GetJob(ctx, jobID)
		if err != nil {
			return nil, err
		}
		var job struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(response, &job); err != nil {
			return nil, fmt.Errorf("decode job status: %w", err)
		}
		status := strings.ToUpper(job.Status)
		switch status {
		case "FINISHED":
			return response, nil
		case "STOPPED", "CANCELED", "CANCELLED", "FAILED", "ERROR":
			return nil, fmt.Errorf("job %s ended with status %s", jobID, status)
		case "PENDING", "RUNNING", "STOPPING", "CANCELING", "CANCELLING":
		default:
			return nil, fmt.Errorf("job %s returned unknown status %q", jobID, job.Status)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func encodeQuery(values map[string]any) string {
	params := url.Values{}
	for key, value := range values {
		params.Set(key, queryValue(value))
	}
	if encoded := params.Encode(); encoded != "" {
		return "?" + encoded
	}
	return ""
}

func queryValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

func multipartBody(name string, content io.Reader, fields map[string]any) (io.Reader, string, error) {
	reader, writer := io.Pipe()
	multipartWriter := multipart.NewWriter(writer)
	contentType := multipartWriter.FormDataContentType()
	go func() {
		var err error
		if content != nil {
			var part io.Writer
			part, err = multipartWriter.CreateFormFile("file", name)
			if err == nil {
				_, err = io.Copy(part, content)
			}
		}
		if err == nil {
			for key, value := range fields {
				if err = multipartWriter.WriteField(key, queryValue(value)); err != nil {
					break
				}
			}
		}
		if closeErr := multipartWriter.Close(); err == nil {
			err = closeErr
		}
		_ = writer.CloseWithError(err)
	}()
	return reader, contentType, nil
}

func mergeMaps(destination, changes map[string]any) {
	for key, change := range changes {
		changeObject, ok := change.(map[string]any)
		if !ok {
			destination[key] = change
			continue
		}
		destinationObject, ok := destination[key].(map[string]any)
		if !ok {
			destinationObject = make(map[string]any)
			destination[key] = destinationObject
		}
		mergeMaps(destinationObject, changeObject)
	}
}
