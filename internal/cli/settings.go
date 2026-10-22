package cli

import (
	"fmt"
	"strings"
)

// saveConfig persists the app's current configuration map.
func (a *App) saveConfig() error {
	return a.store.Save(a.config)
}

// requireConfig verifies that required settings exist and the environment is supported.
func (a *App) requireConfig(keys ...string) error {
	for _, key := range keys {
		if strings.TrimSpace(a.config[key]) == "" {
			return fmt.Errorf("missing %s; set it with '%s config %s VALUE'", key, a.name, key)
		}
	}
	if env := a.config["env"]; env != "" && env != "dev" && env != "staging" && env != "prod" {
		return fmt.Errorf("invalid env %q: expected dev, staging, or prod", env)
	}
	return nil
}

// tokenKey returns the per-app and per-environment token setting key.
func (a *App) tokenKey() string {
	return a.config["app"] + "." + a.config["env"] + ".token"
}

// personKey returns the per-app and per-environment user-name setting key.
func (a *App) personKey() string {
	return a.config["app"] + "." + a.config["env"] + ".person"
}

// requiredToken validates target settings and returns the saved authentication token.
func (a *App) requiredToken() (string, error) {
	if err := a.requireConfig("app", "env"); err != nil {
		return "", err
	}
	token := a.config[a.tokenKey()]
	if token == "" {
		return "", fmt.Errorf("no token for %s-%s; run '%s login'", a.config["app"], a.config["env"], a.name)
	}
	return token, nil
}
