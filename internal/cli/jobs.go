package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const jobPollInterval = 500 * time.Millisecond

// queryString encodes parsed filter values as a URL query string.
func queryString(values map[string]any) string {
	params := url.Values{}
	for key, value := range values {
		params.Set(key, queryValue(value))
	}
	if encoded := params.Encode(); encoded != "" {
		return "?" + encoded
	}
	return ""
}

// waitForJobResponse requires a jobId in a response and polls until that job ends.
func (a *App) waitForJobResponse(ctx context.Context, response []byte) ([]byte, error) {
	var reference struct {
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal(response, &reference); err != nil {
		return nil, fmt.Errorf("decode job reference: %w", err)
	}
	if reference.JobID == "" {
		return nil, errors.New("API response did not contain a jobId")
	}
	return a.waitForJob(ctx, reference.JobID)
}

// waitForJobIfPresent polls a returned job reference, otherwise passing the response through.
func (a *App) waitForJobIfPresent(ctx context.Context, response []byte) ([]byte, error) {
	var reference struct {
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal(response, &reference); err != nil || reference.JobID == "" {
		return response, nil
	}
	return a.waitForJob(ctx, reference.JobID)
}

// waitForJob polls a job until completion, failure, an unknown status, or cancellation.
func (a *App) waitForJob(ctx context.Context, jobID string) ([]byte, error) {
	ticker := time.NewTicker(jobPollInterval)
	defer ticker.Stop()
	for {
		response, err := a.dataRequest(ctx, http.MethodGet, "/status/jobs/"+url.PathEscape(jobID), nil)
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

// controlJob sends a stop, force-stop, cancel, or resume request for a job.
func (a *App) controlJob(ctx context.Context, args []string, operation string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: jobs %s JOB_ID", operation)
	}
	endpointOperation := operation
	if operation == "force-stop" {
		endpointOperation = "forceStop"
	}
	path := "/status/jobs/" + url.PathEscape(args[0]) + "/" + endpointOperation
	token, err := a.requiredToken()
	if err != nil {
		return err
	}
	response, err := a.requestWithOptions(ctx, http.MethodPut, path, nil, nil, "application/json", "application/json", token)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}
