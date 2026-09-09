package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRequiresBaseURLTokenAndValidAuth(t *testing.T) {
	tests := []struct {
		name      string
		base      string
		token     string
		auth      string
		wantField string
	}{
		{name: "base url", token: "secret", wantField: "OPENPROJECT_BASE_URL"},
		{name: "token", base: "https://op.example.test", wantField: "OPENPROJECT_API_TOKEN"},
		{name: "auth", base: "https://op.example.test", token: "secret", auth: "digest", wantField: "OPENPROJECT_AUTH"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OPENPROJECT_BASE_URL", tt.base)
			t.Setenv("OPENPROJECT_API_TOKEN", tt.token)
			t.Setenv("OPENPROJECT_AUTH", tt.auth)
			_, err := Load(LoadOptions{WorkingDir: t.TempDir(), PackageDir: t.TempDir()})
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			var configErr *ConfigError
			if !AsConfigError(err, &configErr) {
				t.Fatalf("Load() error = %T, want *ConfigError", err)
			}
			if configErr.Field != tt.wantField {
				t.Fatalf("ConfigError.Field = %q, want %q", configErr.Field, tt.wantField)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatalf("configuration error leaked token: %q", err)
			}
		})
	}
}

func TestLoadNormalizesAPIRootAndWebOrigin(t *testing.T) {
	tests := []struct {
		base, wantRoot, wantOrigin string
	}{
		{"https://op.example.test", "https://op.example.test/api/v3", "https://op.example.test"},
		{"https://op.example.test/", "https://op.example.test/api/v3", "https://op.example.test"},
		{"https://op.example.test/api/v3", "https://op.example.test/api/v3", "https://op.example.test"},
		{"https://op.example.test/api/v3/", "https://op.example.test/api/v3", "https://op.example.test"},
		{"http://op.example.test:8080/api/v3", "http://op.example.test:8080/api/v3", "http://op.example.test:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.base, func(t *testing.T) {
			t.Setenv("OPENPROJECT_BASE_URL", tt.base)
			t.Setenv("OPENPROJECT_API_TOKEN", "secret")
			t.Setenv("OPENPROJECT_AUTH", "")
			cfg, err := Load(LoadOptions{WorkingDir: t.TempDir(), PackageDir: t.TempDir()})
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.APIV3Root != tt.wantRoot || cfg.WebOrigin != tt.wantOrigin {
				t.Fatalf("Config = %#v, want root=%q origin=%q", cfg, tt.wantRoot, tt.wantOrigin)
			}
			if strings.Count(cfg.APIV3Root, "/api/v3") != 1 {
				t.Fatalf("APIV3Root = %q, duplicate API suffix", cfg.APIV3Root)
			}
		})
	}
}

func TestLoadAuthDefaultsAndBearer(t *testing.T) {
	for _, auth := range []string{"", "basic", "bearer", "BEARER"} {
		t.Run(auth, func(t *testing.T) {
			t.Setenv("OPENPROJECT_BASE_URL", "https://op.example.test")
			t.Setenv("OPENPROJECT_API_TOKEN", "secret")
			t.Setenv("OPENPROJECT_AUTH", auth)
			cfg, err := Load(LoadOptions{WorkingDir: t.TempDir(), PackageDir: t.TempDir()})
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			want := AuthBasic
			if strings.EqualFold(auth, "bearer") {
				want = AuthBearer
			}
			if cfg.Auth != want {
				t.Fatalf("Auth = %q, want %q", cfg.Auth, want)
			}
		})
	}
}

func TestLoadEnvFileParsingAndPrecedence(t *testing.T) {
	workDir := t.TempDir()
	packageDir := t.TempDir()
	explicitDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, ".env"), []byte("OPENPROJECT_BASE_URL=https://cwd.example\nOPENPROJECT_API_TOKEN='cwd token'\nOPENPROJECT_AUTH=basic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageDir, ".env"), []byte("OPENPROJECT_BASE_URL=https://package.example\nOPENPROJECT_API_TOKEN=package-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	explicit := filepath.Join(explicitDir, "override.env")
	if err := os.WriteFile(explicit, []byte("# explicit wins\nexport OPENPROJECT_BASE_URL=\"https://explicit.example/api/v3/\" # comment\nOPENPROJECT_API_TOKEN=explicit-token # comment\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENPROJECT_BASE_URL", "https://inherited.example")
	t.Setenv("OPENPROJECT_API_TOKEN", "inherited-token")
	t.Setenv("OPENPROJECT_AUTH", "")
	cfg, err := Load(LoadOptions{WorkingDir: workDir, PackageDir: packageDir, EnvFile: explicit})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.APIV3Root != "https://explicit.example/api/v3" || cfg.APIToken != "explicit-token" {
		t.Fatalf("explicit env file did not win: %#v", cfg)
	}

	for _, key := range []string{"OPENPROJECT_BASE_URL", "OPENPROJECT_API_TOKEN", "OPENPROJECT_AUTH"} {
		os.Unsetenv(key)
	}
	cfg, err = Load(LoadOptions{WorkingDir: workDir, PackageDir: packageDir})
	if err != nil {
		t.Fatalf("Load() implicit files error = %v", err)
	}
	if cfg.APIV3Root != "https://cwd.example/api/v3" || cfg.APIToken != "cwd token" {
		t.Fatalf("cwd dotenv did not beat package dotenv: %#v", cfg)
	}
}

func TestLoadIgnoresMissingExplicitEnvFileLikePythonReference(t *testing.T) {
	t.Setenv("OPENPROJECT_BASE_URL", "https://inherited.example")
	t.Setenv("OPENPROJECT_API_TOKEN", "inherited-token")
	t.Setenv("OPENPROJECT_AUTH", "bearer")
	missing := filepath.Join(t.TempDir(), "missing.env")

	cfg, err := Load(LoadOptions{
		WorkingDir: t.TempDir(),
		PackageDir: t.TempDir(),
		EnvFile:    missing,
	})
	if err != nil {
		t.Fatalf("Load() with missing explicit env file error = %v, want nil", err)
	}
	if cfg.BaseURL != "https://inherited.example" || cfg.APIToken != "inherited-token" || cfg.Auth != AuthBearer {
		t.Fatalf("Load() with missing explicit env file = %#v, want inherited configuration", cfg)
	}
}

func TestLoadEnvFileLeavesExistingValuesUnlessOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("VALUE=from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VALUE", "from-process")
	values := map[string]string{"VALUE": "from-process"}
	if err := loadEnvFile(values, path, false); err != nil {
		t.Fatal(err)
	}
	if values["VALUE"] != "from-process" {
		t.Fatalf("loadEnvFile override=false changed value to %q", values["VALUE"])
	}
	if err := loadEnvFile(values, path, true); err != nil {
		t.Fatal(err)
	}
	if values["VALUE"] != "from-file" {
		t.Fatalf("loadEnvFile override=true value = %q, want from-file", values["VALUE"])
	}
}
