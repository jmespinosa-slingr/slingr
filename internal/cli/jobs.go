package cli

import (
	"context"
	"fmt"
)

// controlJob sends a stop, force-stop, cancel, or resume request for a job.
func (a *App) controlJob(ctx context.Context, args []string, operation string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: jobs %s JOB_ID", operation)
	}
	response, err := a.application.ControlJob(ctx, args[0], operation)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}
