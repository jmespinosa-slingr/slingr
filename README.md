# Slingr CLI

A Go command-line client for Slingr runtime APIs. The invoked executable name
selects an independent configuration, so one installed binary can be used for
multiple apps through symlinks such as `solutions` and `hq`.

## Install

Requires Go 1.26 or newer.

```sh
mkdir -p "$HOME/.local/bin"
GOBIN="$HOME/.local/bin" go install github.com/jmespinosa-slingr/slingr/cmd/slingr@latest
ln -sfn "$HOME/.local/bin/slingr" "$HOME/.local/bin/solutions"
ln -sfn "$HOME/.local/bin/slingr" "$HOME/.local/bin/hq"
```

Make sure `$HOME/.local/bin` is on your `PATH` (for example, add
`export PATH="$HOME/.local/bin:$PATH"` to `~/.bashrc`). Each alias gets its own
settings and login token.

## Project structure

- `cmd/slingr` — executable entry point and dependency wiring for the API,
  application service, and CLI.
- `internal/cli` — terminal command parsing, configuration, prompts, help,
  completion, response display, and local file I/O.
- `app` — public typed Slingr operations and API workflows, including record
  operations, file transfers, and background-job polling.
- `internal/api` — private HTTP transport, Slingr URL construction, and API errors.
- `internal/config` — JSON configuration storage and alias-specific paths.
- `internal/terminal` — hidden password input.
- `*_test.go` — package and public-API tests.

## Go client

Go projects can import the public `app` package without depending on the CLI or
internal transport packages:

```go
import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jmespinosa-slingr/slingr/app"
)

func main() {
	ctx := context.Background()
	client := app.New(app.Options{
		AppName:    "my-app",
		Env:        "prod",
		Token:      os.Getenv("SLINGR_TOKEN"),
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
	})
	records, err := client.GetRecords(ctx, "orders", map[string]any{"status": "open"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(records))
}
```

The base URL is optional and defaults to the Slingr runtime URL for the
configured app and environment. JSON API responses are returned as bytes so
callers can decode them into application-specific types.

## Configuration

Running the CLI with no command displays help. A command that needs app settings
starts a setup wizard if app, environment, or email is missing. Existing values
are shown as defaults; pressing Enter keeps the current value.

Set the app, environment, and email for each alias:

```sh
solutions config app my-solutions-app
solutions config env dev
solutions config email juan@example.com
```

`config KEY VALUE` stores any key and value; `config KEY` prints that key's
value, and `config` lists all settings. Multiple value arguments are joined
with spaces. Configuration is stored as JSON in
`~/.config/<executable-name>/config.json` (or `$XDG_CONFIG_HOME/<name>`).
`CONFIG_DIR` overrides the directory, and `EXE` overrides the executable name
used for configuration.

## Commands

- `help [COMMAND [SUBCOMMAND...]]` — display the command index or a man-page-style page.
- `config [KEY [VALUE...]]` — list, read, or set configuration.
- `current` — print the configured app and environment, such as `solutions-dev`.
- `version` — display the CLI version.
- `path` — display the configuration file path.
- `app`, `env`, `email` — aliases for reading or setting those config keys.
- `login [PASSWORD] [--impersonate EMAIL]` — log in; prompts without echo when
  the password is omitted. Impersonation requires the appropriate Slingr
  permissions.
- `whoami` — fetch the currently authenticated user.
- `query` / `q ENTITY [--field VALUE ...]` — query records.
- `import ENTITY CSV_FILE [--option VALUE ...]` — import CSV records and wait
  for the background job to finish.
- `export ENTITY OUTPUT_PATH [--filter VALUE ...]` — export CSV records, wait
  for the job, and download the result. Use `-` for standard output; `_fields`
  and `_useFieldNames` are supported API options.
- `audit ENTITY [RECORD_ID] [--filter VALUE ...]` — fetch entity or record
  audit logs.
- `logs [--filter VALUE ...]` — query app monitoring logs.
- `log MESSAGE --level LEVEL [--additionalInfo JSON]` — create an app log.
- `jobs list [--filter VALUE ...]` — list background jobs. Other subcommands
  are `jobs get JOB_ID`, `jobs logs JOB_ID [--filter VALUE ...]`, and
  `jobs stop|force-stop|cancel|resume JOB_ID`.
- `aggregate ENTITY JSON_OPERATIONS` — run an aggregate query using an ordered
  JSON array of operations such as `match`, `group`, and `count`.
- `upload FILE_PATH` — upload a local file and print its metadata, including
  `fileId`.
- `download FILE_ID OUTPUT_PATH` — download a file; use `-` as the output path
  to write the file bytes to standard output. Record files can be downloaded
  with `download ENTITY RECORD_ID FILE_ID OUTPUT_PATH`.
- `get ENTITY RECORD_ID` — fetch a record.
- `new` / `add ENTITY [--field VALUE ...]` — create a record.
- `remove` / `rm ENTITY RECORD_ID` — delete a record. Use query flags such as
  `remove companies --type a` to delete matching records; query deletion waits
  for its background job and requires at least one filter.
- `edit ENTITY RECORD_ID [--field VALUE ...]` — fetch, merge changes, and
  update a record.
- `action ENTITY ACTION_NAME [RECORD_ID] [--field VALUE ...]` — run an entity
  or record action.
- `logout` — log out and remove the current app/environment token.
- `token` — print the current token.

Nested fields use dotted names, for example
`--daySettings.date '2026-10-14'`. A flag value that is valid JSON is decoded as
JSON, supporting strings, numbers, booleans, null, arrays, and objects. Other
values are kept as plain text. To explicitly pass a JSON string, include its
JSON quotes, e.g. `--status='"ready"'`.

Use `solutions help` for the command index or `solutions help edit` for detailed
command help.

```sh
solutions query holidays --country Argentina
solutions new holidays --country Argentina --daySettings.date 2026-10-14
solutions edit holidays d987485b-488e-43c9-b5d4-77ba5dd6950b --active true
solutions action holidays approve --reason 'manual review'
solutions action holidays approve d987485b-488e-43c9-b5d4-77ba5dd6950b --approved true
solutions audit companies --_size 50 --eventTypes CREATE,UPDATE
solutions jobs list --status RUNNING --_size 20
solutions export companies companies.csv --type b --_fields name,address.state
```

The first action form calls the entity action; supplying a record ID calls the
action for that record. API requests use the configured app's runtime API at
`https://<app>.slingrs.io/<env>/runtime/api`.

Aggregate query bodies are ordered arrays of operations, as described by
Slingr's [aggregate query API](https://platform-docs.slingr.io/dev-reference/rest-apis/apps-api/#aggregate-queries):

```sh
solutions aggregate contacts '[{"project":"company,numberOfSkills"},{"group":{"by":"company","totalSkills":"sum(numberOfSkills)"}}]'
```

Files are uploaded through `POST /files` and downloaded through `GET /files/{id}`
or the record-files endpoint. See the [files handling reference](https://platform-docs.slingr.io/dev-reference/rest-apis/apps-api/#files-handling).

Imports, exports, and query-based deletes run as background jobs. The CLI waits
for those jobs to finish; exports are downloaded to the requested output path.
Use `jobs` to inspect or control other jobs.

## Bash completion

Register completion for each alias in `.bashrc`:

```bash
complete -C solutions solutions
complete -C hq hq
```

Completion offers the supported top-level commands.
