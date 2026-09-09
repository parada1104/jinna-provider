// Package config loads the environment needed by the OpenProject client.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// AuthMode controls how the API token is sent to OpenProject.
type AuthMode string

const (
	AuthBasic  AuthMode = "basic"
	AuthBearer AuthMode = "bearer"
)

// Config contains validated connection settings. APIToken is intentionally
// never included in Error messages or a String method.
type Config struct {
	BaseURL   string
	APIToken  string
	Auth      AuthMode
	APIV3Root string
	WebOrigin string
}

// LoadOptions controls dotenv discovery. An explicit EnvFile is loaded last
// and overrides inherited values and discovered .env files. Missing files are
// ignored, including an explicitly supplied path, matching the Python loader.
type LoadOptions struct {
	EnvFile    string
	WorkingDir string
	PackageDir string
}

// ConfigError identifies an invalid or missing configuration setting without
// including the setting's value.
type ConfigError struct {
	Field   string
	Message string
	Cause   error
}

func (e *ConfigError) Error() string {
	if e == nil {
		return "configuration error"
	}
	if e.Message == "" {
		return "configuration error"
	}
	if e.Field == "" {
		return "configuration error: " + e.Message
	}
	return fmt.Sprintf("configuration error (%s): %s", e.Field, e.Message)
}

func (e *ConfigError) Unwrap() error { return e.Cause }

// AsConfigError is a small convenience for callers that need to classify
// configuration failures without importing errors in their boundary package.
func AsConfigError(err error, target **ConfigError) bool { return errors.As(err, target) }

// Load reads process environment values and compatible dotenv files. Values
// already present in the process environment win over implicit .env files;
// EnvFile, when supplied, is an explicit override and wins over everything.
// Missing implicit and explicit files are ignored like the Python reference.
func Load(options LoadOptions) (Config, error) {
	values := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}

	workingDir := options.WorkingDir
	if workingDir == "" {
		workingDir, _ = os.Getwd()
	}
	packageDir := options.PackageDir
	if packageDir == "" {
		if executable, err := os.Executable(); err == nil {
			packageDir = filepath.Dir(executable)
		}
	}

	if workingDir != "" {
		if err := loadEnvFile(values, filepath.Join(workingDir, ".env"), false); err != nil {
			return Config{}, err
		}
	}
	if packageDir != "" && filepath.Clean(packageDir) != filepath.Clean(workingDir) {
		if err := loadEnvFile(values, filepath.Join(packageDir, ".env"), false); err != nil {
			return Config{}, err
		}
	}
	if options.EnvFile != "" {
		if err := loadEnvFile(values, options.EnvFile, true); err != nil {
			return Config{}, err
		}
	}

	return New(
		values["OPENPROJECT_BASE_URL"],
		values["OPENPROJECT_API_TOKEN"],
		AuthMode(values["OPENPROJECT_AUTH"]),
	)
}

// FromEnv is the default process configuration loader.
func FromEnv() (Config, error) { return Load(LoadOptions{}) }

// ConfigFromEnv is a compatibility-oriented alias for FromEnv.
func ConfigFromEnv() (Config, error) { return FromEnv() }

// New validates and normalizes explicit connection settings.
func New(baseURL, apiToken string, auth AuthMode) (Config, error) {
	baseURL = strings.TrimSpace(baseURL)
	apiToken = strings.TrimSpace(apiToken)
	if baseURL == "" {
		return Config{}, &ConfigError{Field: "OPENPROJECT_BASE_URL", Message: "is not set"}
	}
	if apiToken == "" {
		return Config{}, &ConfigError{Field: "OPENPROJECT_API_TOKEN", Message: "is not set"}
	}
	if auth == "" {
		auth = AuthBasic
	}
	auth = AuthMode(strings.ToLower(strings.TrimSpace(string(auth))))
	if auth != AuthBasic && auth != AuthBearer {
		return Config{}, &ConfigError{Field: "OPENPROJECT_AUTH", Message: "must be 'basic' or 'bearer'"}
	}

	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return Config{}, &ConfigError{Field: "OPENPROJECT_BASE_URL", Message: "must be an absolute http or https URL", Cause: err}
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Config{}, &ConfigError{Field: "OPENPROJECT_BASE_URL", Message: "must not contain user info, query, or fragment"}
	}

	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/api/v3") {
		path += "/api/v3"
	}
	root := *u
	root.Path = path
	root.RawPath = ""
	root.RawQuery = ""
	root.Fragment = ""
	origin := &url.URL{Scheme: u.Scheme, Host: u.Host}
	return Config{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		APIToken:  apiToken,
		Auth:      auth,
		APIV3Root: strings.TrimRight(root.String(), "/"),
		WebOrigin: strings.TrimRight(origin.String(), "/"),
	}, nil
}

// LoadEnvFile applies one dotenv file to the supplied values map. It accepts
// KEY=VALUE, optional export prefixes, blank lines, comments, and simple
// single/double quoted values.
func LoadEnvFile(values map[string]string, path string, override bool) error {
	return loadEnvFile(values, path, override)
}

func loadEnvFile(values map[string]string, path string, override bool) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &ConfigError{Field: "env file", Message: "could not be read", Cause: err}
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := parseEnvLine(line)
		if !ok || (!override && hasKey(values, key)) {
			continue
		}
		values[key] = value
	}
	return nil
}

func hasKey(values map[string]string, key string) bool {
	_, ok := values[key]
	return ok
}

func parseEnvLine(line string) (string, string, bool) {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	if strings.HasPrefix(line, "export ") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
	}
	key, raw, ok := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return "", "", false
	}
	for i, r := range key {
		if !(r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r))) {
			return "", "", false
		}
	}
	return key, parseEnvValue(raw), true
}

func parseEnvValue(raw string) string {
	value := strings.TrimSpace(raw)
	if len(value) >= 2 && (value[0] == '\'' || value[0] == '"') {
		quote := value[0]
		for i := 1; i < len(value); i++ {
			if value[i] == quote && value[i-1] != '\\' {
				return value[1:i]
			}
		}
	}
	for i := 1; i < len(value); i++ {
		if value[i] == '#' && unicode.IsSpace(rune(value[i-1])) {
			return strings.TrimSpace(value[:i])
		}
	}
	return value
}
