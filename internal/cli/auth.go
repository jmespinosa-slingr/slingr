package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// login parses password and impersonation arguments before authenticating.
func (a *App) login(ctx context.Context, args []string) error {
	passwordArgs := make([]string, 0, len(args))
	impersonatedEmail := ""
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--impersonate" {
			if impersonatedEmail != "" || index+1 >= len(args) {
				return errors.New("usage: login [PASSWORD] [--impersonate EMAIL]")
			}
			index++
			impersonatedEmail = args[index]
			if impersonatedEmail == "" {
				return errors.New("--impersonate requires an email address")
			}
			continue
		}
		if strings.HasPrefix(arg, "--impersonate=") {
			if impersonatedEmail != "" {
				return errors.New("--impersonate may only be specified once")
			}
			impersonatedEmail = strings.TrimPrefix(arg, "--impersonate=")
			if impersonatedEmail == "" {
				return errors.New("--impersonate requires an email address")
			}
			continue
		}
		passwordArgs = append(passwordArgs, arg)
	}
	return a.loginAs(ctx, passwordArgs, impersonatedEmail)
}

// loginAs authenticates the configured user and persists the returned token.
func (a *App) loginAs(ctx context.Context, args []string, impersonatedEmail string) error {
	if err := a.requireConfig("app", "env", "email"); err != nil {
		return err
	}
	password := strings.Join(args, " ")
	if password == "" {
		if a.passwordPrompt == nil {
			return errors.New("password prompt is not configured")
		}
		var err error
		password, err = a.passwordPrompt(a.input, a.errorOutput)
		if err != nil {
			return err
		}
	}
	payload := map[string]any{"email": a.config["email"], "password": password}
	if impersonatedEmail != "" {
		payload["emailImpersonatedUser"] = impersonatedEmail
	}
	response, err := a.request(ctx, http.MethodPost, "/auth/login", payload, "")
	if err != nil {
		return err
	}
	var auth struct {
		Token    string `json:"token"`
		UserName string `json:"userName"`
	}
	if err := json.Unmarshal(response, &auth); err != nil {
		return fmt.Errorf("decode login response: %w", err)
	}
	if auth.Token == "" {
		return errors.New("login response did not contain a token")
	}
	a.config[a.tokenKey()] = auth.Token
	if auth.UserName != "" {
		a.config[a.personKey()] = auth.UserName
	}
	if err := a.saveConfig(); err != nil {
		return err
	}
	return a.writeResponse([]byte(`{"success":true}`))
}

// logout ends the current session and removes its saved token and user name.
func (a *App) logout(ctx context.Context, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: logout")
	}
	token, err := a.requiredToken()
	if err != nil {
		return err
	}
	response, err := a.request(ctx, http.MethodPost, "/auth/logout", nil, token)
	if err != nil {
		return err
	}
	delete(a.config, a.tokenKey())
	delete(a.config, a.personKey())
	if err := a.saveConfig(); err != nil {
		return err
	}
	return a.writeResponse(response)
}

// printToken writes the token associated with the configured app and environment.
func (a *App) printToken(_ context.Context, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: token")
	}
	token, err := a.requiredToken()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.output, token)
	return err
}

// whoami fetches and prints the current authenticated user.
func (a *App) whoami(ctx context.Context, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: whoami")
	}
	token, err := a.requiredToken()
	if err != nil {
		return err
	}
	response, err := a.requestWithOptions(ctx, http.MethodGet, "/users/current", nil, nil, "application/json", "application/json", token)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}
