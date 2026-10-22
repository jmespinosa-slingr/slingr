package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// logs queries app monitoring logs using the supplied filters.
func (a *App) logs(ctx context.Context, args []string) error {
	filters, err := parseFlagValues(args)
	if err != nil {
		return err
	}
	response, err := a.application.GetLogs(ctx, filters)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// createLog writes a monitoring log entry with its required level and optional fields.
func (a *App) createLog(ctx context.Context, args []string) error {
	flagsStart := len(args)
	for index, arg := range args {
		if strings.HasPrefix(arg, "--") {
			flagsStart = index
			break
		}
	}
	message := strings.Join(args[:flagsStart], " ")
	if message == "" {
		return errors.New("usage: log MESSAGE --level LEVEL [--additionalInfo JSON]")
	}
	fields, err := parseFlagValues(args[flagsStart:])
	if err != nil {
		return err
	}
	level, ok := fields["level"]
	if !ok || fmt.Sprint(level) == "" {
		return errors.New("--level is required")
	}
	payload := map[string]any{"message": message, "level": level}
	if additionalInfo, ok := fields["additionalInfo"]; ok {
		payload["additionalInfo"] = additionalInfo
	}
	_, err = a.requiredToken()
	if err != nil {
		return err
	}
	response, err := a.application.CreateLog(ctx, payload)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// listJobs queries background jobs using the supplied filters.
func (a *App) listJobs(ctx context.Context, args []string) error {
	filters, err := parseFlagValues(args)
	if err != nil {
		return err
	}
	response, err := a.application.ListJobs(ctx, filters)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// getJob fetches a background job by ID.
func (a *App) getJob(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: jobs get JOB_ID")
	}
	response, err := a.application.GetJob(ctx, args[0])
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// getJobLogs fetches a background job's logs using optional filters.
func (a *App) getJobLogs(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: jobs logs JOB_ID [--filter VALUE ...]")
	}
	filters, err := parseFlagValues(args[1:])
	if err != nil {
		return err
	}
	response, err := a.application.GetJobLogs(ctx, args[0], filters)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}
