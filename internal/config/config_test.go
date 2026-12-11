package config

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, key := range keys {
		prev, ok := os.LookupEnv(key)
		t.Cleanup(func() {
			if ok {
				_ = os.Setenv(key, prev)
			} else {
				_ = os.Unsetenv(key)
			}
		})
		_ = os.Unsetenv(key)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	unsetEnv(t, "PORT", "APP_ENV", "TRUSTED_PROXIES")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want %q", cfg.Port, "8080")
	}
	if cfg.Env != EnvProduction {
		t.Errorf("Env = %q, want %q", cfg.Env, EnvProduction)
	}
	if cfg.IsDev() {
		t.Error("IsDev() = true, want false")
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Errorf("TrustedProxies = %v, want empty", cfg.TrustedProxies)
	}
}

func TestLoadConfigFromEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PORT", " 9090 ")
	t.Setenv("APP_ENV", "Development")
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1, 10.1.2.3/8, , ::ffff:192.0.2.5, 2001:db8:1::/48")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.Port != "9090" {
		t.Errorf("Port = %q, want %q", cfg.Port, "9090")
	}
	if cfg.Env != EnvDevelopment || !cfg.IsDev() {
		t.Errorf("Env = %q (IsDev=%v), want development", cfg.Env, cfg.IsDev())
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.0.2.5/32"),
		netip.MustParsePrefix("2001:db8:1::/48"),
	}
	if !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
}

func TestLoadConfigDotEnvAndPrecedence(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	unsetEnv(t, "PORT", "APP_ENV", "TRUSTED_PROXIES")

	dotEnv := "PORT=4000\nAPP_ENV=development\nTRUSTED_PROXIES=10.0.0.0/8\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotEnv), 0o600); err != nil {
		t.Fatal(err)
	}
	// Real environment variables override .env.
	t.Setenv("PORT", "5000")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.Port != "5000" {
		t.Errorf("Port = %q, want %q (env overrides .env)", cfg.Port, "5000")
	}
	if !cfg.IsDev() {
		t.Errorf("Env = %q, want development from .env", cfg.Env)
	}
	if want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}; !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "invalid APP_ENV",
			env:     map[string]string{"APP_ENV": "staging"},
			wantErr: "APP_ENV",
		},
		{
			name:    "invalid bare IP",
			env:     map[string]string{"TRUSTED_PROXIES": "not-an-ip"},
			wantErr: "TRUSTED_PROXIES",
		},
		{
			name:    "invalid CIDR",
			env:     map[string]string{"TRUSTED_PROXIES": "10.0.0.0/99"},
			wantErr: "TRUSTED_PROXIES",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			unsetEnv(t, "PORT", "APP_ENV", "TRUSTED_PROXIES")
			for k, v := range test.env {
				t.Setenv(k, v)
			}
			_, err := LoadConfig()
			if err == nil {
				t.Fatal("LoadConfig() error = nil, want error")
			}
			if !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("error = %q, want substring %q", err.Error(), test.wantErr)
			}
		})
	}
}
