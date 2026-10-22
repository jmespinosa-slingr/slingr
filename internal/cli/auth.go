package cli

import (
	"context"
	"errors"
	"fmt"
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
	auth, err := a.application.Login(ctx, a.config["email"], password, impersonatedEmail)
	if err != nil {
		return err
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
	_, err := a.requiredToken()
	if err != nil {
		return err
	}
	response, err := a.application.Logout(ctx)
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
	_, err := a.requiredToken()
	if err != nil {
		return err
	}
	response, err := a.application.CurrentUser(ctx)
	if err != nil {
		return err
	}
	return a.writeResponse(response)
}
