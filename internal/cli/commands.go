package cli

import "context"

var loginCmd = &Command{
	Name:        "login",
	Summary:     "authenticate and save an app/environment token",
	Synopsis:    "[PASSWORD] [--impersonate EMAIL]",
	Description: "Authenticates with the configured email. If PASSWORD is omitted, reads it from the terminal without echo. Use --impersonate to log in as another user when permitted.",
	Arguments:   []string{"PASSWORD: optional password; prefer the hidden interactive prompt.", "--impersonate EMAIL: optional email address of the user to impersonate."},
	Examples:    []string{"login", "login --impersonate employee@example.com"},
	Endpoints:   []string{"POST /auth/login"},
	Handler:     (*App).login,
}

var logoutCmd = &Command{
	Name:        "logout",
	Summary:     "end the current app/environment session",
	Description: "Calls the logout endpoint with the saved token and removes the token and associated user name from this alias's configuration.",
	Examples:    []string{"logout"},
	Endpoints:   []string{"POST /auth/logout"},
	Handler:     (*App).logout,
}

var tokenCmd = &Command{
	Name:        "token",
	Summary:     "print the current app/environment token",
	Description: "Prints the token saved for the configured app and environment for this executable alias.",
	Examples:    []string{"token"},
	Handler:     (*App).printToken,
}

var whoamiCmd = &Command{
	Name:        "whoami",
	Summary:     "show the currently authenticated user",
	Description: "Fetches the current user associated with the saved app/environment token.",
	Examples:    []string{"whoami"},
	Endpoints:   []string{"GET /users/current"},
	Handler:     (*App).whoami,
}

var queryCmd = &Command{
	Name:        "query",
	Summary:     "query records in an entity",
	Synopsis:    "ENTITY [--field VALUE ...]",
	Description: "Sends each field/value pair as a query parameter. Dotted field names stay dotted in the query string. Values that are valid JSON use their JSON representation; other values are sent as text.",
	Arguments:   []string{"ENTITY: entity name.", "--field VALUE: zero or more query criteria."},
	Examples:    []string{"query holidays --country Argentina", "query orders --status active --amount 12"},
	Endpoints:   []string{"GET /data/{entityName}?{key}={value}"},
	Aliases:     []CommandAlias{{Name: "q"}},
	Handler:     (*App).query,
}

var aggregateCmd = &Command{
	Name:        "aggregate",
	Summary:     "run an aggregate query against an entity",
	Synopsis:    "ENTITY JSON_OPERATIONS",
	Description: "Sends an ordered JSON array of aggregation operations to the entity aggregate endpoint. Each array element is one operation in the query chain.",
	Arguments:   []string{"ENTITY: entity name.", "JSON_OPERATIONS: JSON array containing the ordered aggregation operations."},
	Examples:    []string{`aggregate contacts '[{"project":"company,numberOfSkills"},{"group":{"by":"company","totalSkills":"sum(numberOfSkills)"}}]'`},
	Endpoints:   []string{"PUT /data/{entityName}/aggregate"},
	Handler:     (*App).aggregate,
}

var getCmd = &Command{
	Name:        "get",
	Summary:     "fetch one record",
	Synopsis:    "ENTITY RECORD_ID",
	Description: "Returns the record identified by ENTITY and RECORD_ID.",
	Arguments:   []string{"ENTITY: entity name.", "RECORD_ID: record identifier."},
	Examples:    []string{"get holidays d987485b-488e-43c9-b5d4-77ba5dd6950b"},
	Endpoints:   []string{"GET /data/{entityName}/{recordId}"},
	Handler:     (*App).get,
}

var newCmd = &Command{
	Name:        "new",
	Summary:     "create a record",
	Synopsis:    "ENTITY [--field VALUE ...]",
	Description: "Builds a JSON object from the supplied fields and creates a record. Dotted field names create nested objects. A value that is valid JSON is decoded as JSON; other values remain text.",
	Arguments:   []string{"ENTITY: entity name.", "--field VALUE: zero or more record fields."},
	Examples:    []string{"new holidays --country Argentina --daySettings.date 2026-10-14"},
	Endpoints:   []string{"POST /data/{entityName}"},
	Aliases:     []CommandAlias{{Name: "add"}},
	Handler:     (*App).create,
}

var removeCmd = &Command{
	Name:        "remove",
	Summary:     "delete records",
	Synopsis:    "ENTITY RECORD_ID | ENTITY [--filter VALUE ...]",
	Description: "Deletes one record by ID or deletes records matching query flags. Query deletion waits for its background job and requires at least one filter.",
	Arguments:   []string{"ENTITY: entity name.", "RECORD_ID: optional record identifier; omit it to delete by query.", "--filter VALUE: query criteria for a filtered deletion."},
	Examples:    []string{"remove holidays d987485b-488e-43c9-b5d4-77ba5dd6950b", "remove companies --type a --_async true"},
	Endpoints:   []string{"DELETE /data/{entityName}/{recordId}", "DELETE /data/{entityName}?{queryParameters}"},
	Aliases:     []CommandAlias{{Name: "rm"}},
	Handler:     (*App).remove,
}

var editCmd = &Command{
	Name:        "edit",
	Summary:     "merge changes into an existing record",
	Synopsis:    "ENTITY RECORD_ID [--field VALUE ...]",
	Description: "Fetches the existing record, recursively merges the supplied fields into its JSON object, then sends the updated record. Nested fields use dotted names.",
	Arguments:   []string{"ENTITY: entity name.", "RECORD_ID: record identifier.", "--field VALUE: one or more values to merge into the record."},
	Examples:    []string{"edit holidays d987485b-488e-43c9-b5d4-77ba5dd6950b --daySettings.date 2026-10-10"},
	Endpoints:   []string{"GET /data/{entityName}/{recordId}", "PUT /data/{entityName}/{recordId}"},
	Handler:     (*App).edit,
}

var actionCmd = &Command{
	Name:        "action",
	Summary:     "run an entity-level or record-level action",
	Synopsis:    "ENTITY ACTION_NAME [RECORD_ID] [--field VALUE ...]",
	Description: "ACTION_NAME is required. If RECORD_ID is supplied, runs that action for the record; otherwise, runs the action over the entity. If the API returns a job reference, the CLI waits for completion.",
	Arguments:   []string{"ENTITY: entity name.", "ACTION_NAME: action name to invoke.", "RECORD_ID: optional record identifier; omit for an entity-level action.", "--field VALUE: zero or more action payload fields."},
	Examples:    []string{"action holidays refresh --force true", "action holidays approve d987485b-488e-43c9-b5d4-77ba5dd6950b --country USA"},
	Endpoints:   []string{"PUT /data/{entityName}/{actionName}", "PUT /data/{entityName}/{recordId}/{actionName}"},
	Handler:     (*App).action,
}

var importCmd = &Command{
	Name:        "import",
	Summary:     "import records from a CSV file",
	Synopsis:    "ENTITY CSV_FILE [--option VALUE ...]",
	Description: "Uploads a CSV file to import records, waits for the background job to finish, and prints its final result.",
	Arguments:   []string{"ENTITY: entity to import into.", "CSV_FILE: path to the CSV input.", "--option VALUE: optional import settings such as --performValidations false."},
	Examples:    []string{"import companies ./companies.csv"},
	Endpoints:   []string{"POST /data/{entityName}/import", "GET /status/jobs/{id}"},
	Handler:     (*App).importRecords,
}

var exportCmd = &Command{
	Name:        "export",
	Summary:     "export records to a CSV file",
	Synopsis:    "ENTITY OUTPUT_PATH [--filter VALUE ...]",
	Description: "Starts an export job, waits for it to finish, downloads the CSV, and prints the completed job result. Use - as OUTPUT_PATH to write CSV to standard output.",
	Arguments:   []string{"ENTITY: entity to export.", "OUTPUT_PATH: CSV destination, or - for standard output.", "--filter VALUE: query and export options such as --type b or --_fields name,address.state."},
	Examples:    []string{"export companies ./companies.csv --type b --_fields name,address.state"},
	Endpoints:   []string{"PUT /data/{entityName}/export", "GET /status/jobs/{id}", "GET /files/{id}"},
	Handler:     (*App).exportRecords,
}

var auditCmd = &Command{
	Name:        "audit",
	Summary:     "query entity or record audit logs",
	Synopsis:    "ENTITY [RECORD_ID] [--filter VALUE ...]",
	Description: "Queries audit logs for an entity or one record, with optional pagination and event/time filters.",
	Arguments:   []string{"ENTITY: entity name.", "RECORD_ID: optional record identifier.", "--filter VALUE: audit query filters such as --_size, --_offset, --eventTypes, --from, or --to."},
	Examples:    []string{"audit companies --_size 50 --eventTypes CREATE,UPDATE", "audit companies record-1 --_size 20"},
	Endpoints:   []string{"GET /data/{entityName}/auditLogs", "GET /data/{entityName}/{recordId}/auditLogs"},
	Handler:     (*App).auditLogs,
}

var logsCmd = &Command{
	Name:        "logs",
	Summary:     "query app monitoring logs",
	Synopsis:    "[--filter VALUE ...]",
	Description: "Queries app logs with optional user, time, level, message, and pagination filters.",
	Arguments:   []string{"--filter VALUE: log query filters such as --period, --level, --message, --_size, or --_offset."},
	Examples:    []string{"logs --period today --level ERROR"},
	Endpoints:   []string{"GET /status/logs"},
	Handler:     (*App).logs,
}

var logCmd = &Command{
	Name:        "log",
	Summary:     "create an app monitoring log entry",
	Synopsis:    "MESSAGE --level LEVEL [--additionalInfo JSON]",
	Description: "Creates an app log entry. The level is required; additionalInfo is optional.",
	Arguments:   []string{"MESSAGE: log message.", "--level LEVEL: required log level.", "--additionalInfo JSON: optional JSON object with extra fields."},
	Examples:    []string{`log "maintenance started" --level INFO --additionalInfo '{"source":"cli"}'`},
	Endpoints:   []string{"POST /status/logs"},
	Handler:     (*App).createLog,
}

var jobsCmd = &Command{
	Name:        "jobs",
	Summary:     "inspect and control background jobs",
	Synopsis:    "SUBCOMMAND",
	Description: "Lists jobs, fetches job details and logs, and controls job execution.",
	Children: []*Command{
		{
			Name:        "list",
			Summary:     "list background jobs",
			Synopsis:    "[--filter VALUE ...]",
			Description: "Lists jobs with optional type, status, date, error, and pagination filters.",
			Arguments:   []string{"--filter VALUE: job list criteria such as --status RUNNING or --_size 20."},
			Examples:    []string{"jobs list --status RUNNING --_size 20"},
			Endpoints:   []string{"GET /status/jobs"},
			Handler:     (*App).listJobs,
		},
		{
			Name:        "get",
			Summary:     "fetch a background job",
			Synopsis:    "JOB_ID",
			Description: "Returns status, progress, results, and other details for a job.",
			Arguments:   []string{"JOB_ID: background job identifier."},
			Examples:    []string{"jobs get 588f8357b45fc9000bc1bd2a"},
			Endpoints:   []string{"GET /status/jobs/{id}"},
			Handler:     (*App).getJob,
		},
		{
			Name:        "logs",
			Summary:     "query logs for a background job",
			Synopsis:    "JOB_ID [--filter VALUE ...]",
			Description: "Returns job logs with optional time, level, message, and pagination filters.",
			Arguments:   []string{"JOB_ID: background job identifier.", "--filter VALUE: job log criteria."},
			Examples:    []string{"jobs logs 588f8357b45fc9000bc1bd2a --level ERROR"},
			Endpoints:   []string{"GET /status/jobs/{id}/logs"},
			Handler:     (*App).getJobLogs,
		},
		jobControlCmd("stop", "gracefully stop a background job"),
		jobControlCmd("force-stop", "forcefully stop a background job"),
		jobControlCmd("cancel", "cancel a stopped background job"),
		jobControlCmd("resume", "resume a stopped background job"),
	},
}

// jobControlCmd creates a jobs subcommand that controls a job with operation.
func jobControlCmd(operation, summary string) *Command {
	endpointOperation := operation
	if endpointOperation == "force-stop" {
		endpointOperation = "forceStop"
	}
	return &Command{
		Name:        operation,
		Summary:     summary,
		Synopsis:    "JOB_ID",
		Description: summary + " for JOB_ID.",
		Arguments:   []string{"JOB_ID: background job identifier."},
		Examples:    []string{"jobs " + operation + " 588f8357b45fc9000bc1bd2a"},
		Endpoints:   []string{"PUT /status/jobs/{id}/" + endpointOperation},
		Handler: func(a *App, ctx context.Context, args []string) error {
			return a.controlJob(ctx, args, operation)
		},
	}
}
