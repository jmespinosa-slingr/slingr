package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/jmespinosa-slingr/slingr/app"
	"github.com/jmespinosa-slingr/slingr/internal/cli"
	"github.com/jmespinosa-slingr/slingr/internal/config"
	"github.com/jmespinosa-slingr/slingr/internal/terminal"
)

var version = "dev"

// main wires process configuration and dependencies before running the CLI.
func main() {
	name := os.Getenv("EXE")
	if name == "" {
		name = filepath.Base(os.Args[0])
	}
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "slingr"
	}
	completionPoint, _ := strconv.Atoi(os.Getenv("COMP_POINT"))

	configPath := config.PathFor(
		name,
		os.Getenv("HOME"),
		os.Getenv("XDG_CONFIG_HOME"),
		os.Getenv("CONFIG_DIR"),
	)
	store := config.NewFileStore(configPath)
	applicationService := app.New(app.Options{
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
		BaseURL:    os.Getenv("SLINGR_API_URL"),
	})
	application, err := cli.New(cli.Options{
		Name:            name,
		Version:         version,
		ConfigPath:      configPath,
		Store:           store,
		Application:     applicationService,
		Input:           os.Stdin,
		Output:          os.Stdout,
		ErrorOutput:     os.Stderr,
		PasswordPrompt:  terminal.ReadPassword,
		CompletionLine:  os.Getenv("COMP_LINE"),
		CompletionPoint: completionPoint,
	})
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err = application.Run(ctx, os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
