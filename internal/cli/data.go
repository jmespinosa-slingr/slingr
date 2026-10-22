package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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
	token, err := a.requiredToken()
	if err != nil {
		return err
	}
	params, err := parseFlagValues(args[1:])
	if err != nil {
		return err
	}
	values := url.Values{}
	for key, value := range params {
		values.Set(key, queryValue(value))
	}
	path := "/data/" + url.PathEscape(args[0])
	if encoded := values.Encode(); encoded != "" {
		path += "?" + encoded
	}
	response, err := a.request(ctx, http.MethodGet, path, nil, token)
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
	response, err := a.dataRequest(ctx, http.MethodPut, "/data/"+url.PathEscape(args[0])+"/aggregate", payload)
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
	response, err := a.dataRequest(ctx, http.MethodGet, "/data/"+url.PathEscape(args[0])+"/"+url.PathEscape(args[1]), nil)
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
	response, err := a.dataRequest(ctx, http.MethodPost, "/data/"+url.PathEscape(args[0]), payload)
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
		response, err := a.dataRequest(ctx, http.MethodDelete, "/data/"+url.PathEscape(args[0])+"/"+url.PathEscape(args[1]), nil)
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
	filters["_async"] = true
	path := "/data/" + url.PathEscape(args[0]) + queryString(filters)
	response, err := a.dataRequest(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	completed, err := a.waitForJobResponse(ctx, response)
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
	path := "/data/" + url.PathEscape(args[0]) + "/" + url.PathEscape(args[1])
	currentBody, err := a.dataRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	var current map[string]any
	if err := json.Unmarshal(currentBody, &current); err != nil {
		return fmt.Errorf("decode existing record: %w", err)
	}
	if current == nil {
		return errors.New("existing record response must be a JSON object")
	}
	mergeMaps(current, changes)
	response, err := a.dataRequest(ctx, http.MethodPut, path, current)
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
	path := "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(actionName)
	if recordID != "" {
		path = "/data/" + url.PathEscape(entity) + "/" + url.PathEscape(recordID) + "/" + url.PathEscape(actionName)
	}
	payload, err := parseFlags(args[index:])
	if err != nil {
		return err
	}
	response, err := a.dataRequest(ctx, http.MethodPut, path, payload)
	if err != nil {
		return err
	}
	response, err = a.waitForJobIfPresent(ctx, response)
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
