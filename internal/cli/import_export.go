package cli

import (
	"context"
	"errors"
	"fmt"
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
	file, err := os.Open(args[1])
	if err != nil {
		return fmt.Errorf("open import file: %w", err)
	}
	defer file.Close()

	completed, err := a.application.ImportRecords(ctx, args[0], filepath.Base(args[1]), file, options)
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
	result, err := a.application.ExportRecords(ctx, args[0], filters)
	if err != nil {
		return err
	}
	if args[1] == "-" {
		_, err := a.output.Write(result.FileData)
		return err
	}
	if err := os.WriteFile(args[1], result.FileData, 0644); err != nil {
		return fmt.Errorf("write export file: %w", err)
	}
	return a.writeResponse(result.Job)
}
