package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// validateEntityName rejects missing, blank, and flag-like entity arguments.
func validateEntityName(args []string, usage string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	name := strings.TrimSpace(args[0])
	if name == "" || strings.HasPrefix(name, "--") {
		return errors.New(usage)
	}
	return nil
}

// query fetches records matching the supplied entity query parameters.
func (a *App) query(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: query ENTITY [--field VALUE ...]"); err != nil {
		return err
	}
	_, err := a.requiredToken()
	if err != nil {
		return err
	}
	params, err := parseFlagValues(args[1:])
	if err != nil {
		return err
	}
	response, err := a.application.GetRecords(ctx, args[0], params)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// aggregate runs an ordered aggregation pipeline for an entity.
func (a *App) aggregate(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: aggregate ENTITY JSON_OPERATIONS"); err != nil {
		return err
	}
	if len(args) != 2 {
		return errors.New("usage: aggregate ENTITY JSON_OPERATIONS")
	}
	var payload []any
	if err := json.Unmarshal([]byte(args[1]), &payload); err != nil {
		return fmt.Errorf("decode aggregate operations: %w", err)
	}
	if payload == nil {
		return errors.New("aggregate operations must be a JSON array")
	}
	response, err := a.application.AggregateRecords(ctx, args[0], payload)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// get fetches and prints a record by entity and record ID.
func (a *App) get(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: get ENTITY RECORD_ID"); err != nil {
		return err
	}
	if len(args) != 2 {
		return errors.New("usage: get ENTITY RECORD_ID")
	}
	response, err := a.application.GetRecord(ctx, args[0], args[1])
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// create creates a record from the supplied field flags.
func (a *App) create(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: new ENTITY [--field VALUE ...]"); err != nil {
		return err
	}
	payload, err := parseFlags(args[1:])
	if err != nil {
		return err
	}
	response, err := a.application.CreateRecord(ctx, args[0], payload)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// remove deletes one record or asynchronously deletes records matching filters.
func (a *App) remove(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: remove ENTITY RECORD_ID | remove ENTITY --filter VALUE ..."); err != nil {
		return err
	}
	if len(args) < 2 {
		return errors.New("usage: remove ENTITY RECORD_ID | remove ENTITY --filter VALUE ...")
	}
	if !strings.HasPrefix(args[1], "--") {
		if len(args) != 2 {
			return errors.New("record deletion does not accept query flags")
		}
		response, err := a.application.DeleteRecord(ctx, args[0], args[1])
		if err != nil {
			return err
		}
		return a.writeResponse(response)
	}
	filters, err := parseFlagValues(args[1:])
	if err != nil {
		return err
	}
	hasFilter := false
	for key := range filters {
		switch key {
		case "_async", "_lowPriority", "_triggerEvents", "_cascadeOperations", "_cascatdeOperations":
		default:
			hasFilter = true
		}
	}
	if !hasFilter {
		return errors.New("query deletion requires at least one filter")
	}
	completed, err := a.application.DeleteRecords(ctx, args[0], filters)
	if err != nil {
		return err
	}
	return a.writeResponse(completed)
}

// edit fetches a record, merges field changes, and updates the record.
func (a *App) edit(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: edit ENTITY RECORD_ID [--field VALUE ...]"); err != nil {
		return err
	}
	if len(args) < 2 {
		return errors.New("usage: edit ENTITY RECORD_ID [--field VALUE ...]")
	}
	changes, err := parseFlags(args[2:])
	if err != nil {
		return err
	}
	response, err := a.application.UpdateRecord(ctx, args[0], args[1], changes)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// action invokes an entity-level or record-level action and waits for any job.
func (a *App) action(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: action ENTITY ACTION_NAME [RECORD_ID] [--field VALUE ...]"); err != nil {
		return err
	}
	if len(args) < 2 {
		return errors.New("usage: action ENTITY ACTION_NAME [RECORD_ID] [--field VALUE ...]")
	}
	entity, actionName := args[0], args[1]
	index := 2
	recordID := ""
	if index < len(args) && !strings.HasPrefix(args[index], "--") {
		recordID = args[index]
		index++
	}
	payload, err := parseFlags(args[index:])
	if err != nil {
		return err
	}
	response, err := a.application.RunAction(ctx, entity, actionName, recordID, payload)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}

// writeResponse pretty-prints JSON responses and passes through non-JSON content.
func (a *App) writeResponse(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, trimmed, "", "  ") == nil {
		trimmed = pretty.Bytes()
	}
	_, err := fmt.Fprintln(a.output, string(trimmed))
	return err
}
