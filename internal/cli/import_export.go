package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// importRecords uploads a CSV file, starts an import, and waits for its job result.
func (a *App) importRecords(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: import ENTITY CSV_FILE [--option VALUE ...]"); err != nil {
		return err
	}
	if len(args) < 2 {
		return errors.New("usage: import ENTITY CSV_FILE [--option VALUE ...]")
	}
	options, err := parseFlagValues(args[2:])
	if err != nil {
		return err
	}
	token, err := a.requiredToken()
	if err != nil {
		return err
	}
	file, err := os.Open(args[1])
	if err != nil {
		return fmt.Errorf("open import file: %w", err)
	}
	defer file.Close()

	reader, writer := io.Pipe()
	multipartWriter := multipart.NewWriter(writer)
	contentType := multipartWriter.FormDataContentType()
	go func() {
		part, writeErr := multipartWriter.CreateFormFile("file", filepath.Base(args[1]))
		if writeErr == nil {
			_, writeErr = io.Copy(part, file)
		}
		if writeErr == nil {
			for key, value := range options {
				if writeErr = multipartWriter.WriteField(key, queryValue(value)); writeErr != nil {
					break
				}
			}
		}
		if closeErr := multipartWriter.Close(); writeErr == nil {
			writeErr = closeErr
		}
		_ = writer.CloseWithError(writeErr)
	}()

	path := "/data/" + url.PathEscape(args[0]) + "/import"
	response, err := a.requestWithOptions(ctx, http.MethodPost, path, nil, reader, contentType, "application/json", token)
	if err != nil {
		return err
	}
	completed, err := a.waitForJobResponse(ctx, response)
	if err != nil {
		return err
	}
	return a.writeResponse(completed)
}

// exportRecords starts an export job, downloads its CSV output, and prints the result.
func (a *App) exportRecords(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: export ENTITY OUTPUT_PATH [--filter VALUE ...]"); err != nil {
		return err
	}
	if len(args) < 2 {
		return errors.New("usage: export ENTITY OUTPUT_PATH [--filter VALUE ...]")
	}
	filters, err := parseFlagValues(args[2:])
	if err != nil {
		return err
	}
	token, err := a.requiredToken()
	if err != nil {
		return err
	}
	path := "/data/" + url.PathEscape(args[0]) + "/export" + queryString(filters)
	response, err := a.requestWithOptions(ctx, http.MethodPut, path, nil, nil, "application/json", "application/json", token)
	if err != nil {
		return err
	}
	completed, err := a.waitForJobResponse(ctx, response)
	if err != nil {
		return err
	}
	var job struct {
		Results struct {
			FileID string `json:"fileId"`
		} `json:"results"`
	}
	if err := json.Unmarshal(completed, &job); err != nil {
		return fmt.Errorf("decode export job result: %w", err)
	}
	if job.Results.FileID == "" {
		return errors.New("completed export job did not contain results.fileId")
	}
	fileData, err := a.requestWithOptions(ctx, http.MethodGet, "/files/"+url.PathEscape(job.Results.FileID), nil, nil, "", "*/*", token)
	if err != nil {
		return err
	}
	if args[1] == "-" {
		_, err := a.output.Write(fileData)
		return err
	}
	if err := os.WriteFile(args[1], fileData, 0644); err != nil {
		return fmt.Errorf("write export file: %w", err)
	}
	return a.writeResponse(completed)
}
