package cli

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// auditLogs queries audit history for an entity or one of its records.
func (a *App) auditLogs(ctx context.Context, args []string) error {
	if err := validateEntityName(args, "usage: audit ENTITY [RECORD_ID] [--filter VALUE ...]"); err != nil {
		return err
	}
	entity := args[0]
	filtersStart := 1
	recordID := ""
	if filtersStart < len(args) && !strings.HasPrefix(args[filtersStart], "--") {
		recordID = args[filtersStart]
		filtersStart++
	}
	filters, err := parseFlagValues(args[filtersStart:])
	if err != nil {
		return err
	}
	path := "/data/" + url.PathEscape(entity)
	if recordID == "" {
		path += "/auditLogs"
	} else {
		path += "/" + url.PathEscape(recordID) + "/auditLogs"
	}
	response, err := a.dataRequest(ctx, http.MethodGet, path+queryString(filters), nil)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}
