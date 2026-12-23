package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func withIDs(t *testing.T, uid, euid int) {
	t.Helper()
	oldUID, oldEUID := getuid, geteuid
	getuid = func() int { return uid }
	geteuid = func() int { return euid }
	t.Cleanup(func() {
		getuid, geteuid = oldUID, oldEUID
	})
}

func TestIsRealRootOnlyForRealRoot(t *testing.T) {
	tests := []struct {
		name     string
		uid      int
		euid     int
		expected bool
	}{
		{"real root", 0, 0, true},
		{"setgid non-root", 1000, 1000, false},
		{"setuid-root style", 1000, 0, false},
		{"root real uid with dropped euid", 0, 1000, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withIDs(t, tt.uid, tt.euid)
			if got := isRealRoot(); got != tt.expected {
				t.Fatalf("isRealRoot() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestInitRequiresRealRoot(t *testing.T) {
	tests := []struct {
		name    string
		uid     int
		euid    int
		wantErr bool
	}{
		{"non-root", 1000, 1000, true},
		{"setuid-root style", 1000, 0, true},
		{"setgid with root real uid", 0, 1000, true},
		{"real root", 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withIDs(t, tt.uid, tt.euid)
			err := requireAllowedInvocation(initCmd)
			if tt.wantErr && err == nil {
				t.Fatal("expected init to be refused, got nil error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected init to be allowed for real root, got: %v", err)
			}
		})
	}
}

func TestNonRootAllowsOnlyFixedAuthFlow(t *testing.T) {
	withIDs(t, 1000, 1000)

	allowed := []string{"auth", "version", "help", "completion"}
	for _, name := range allowed {
		cmd := &cobra.Command{Use: name}
		if err := requireAllowedInvocation(cmd); err != nil {
			t.Fatalf("command %q should be allowed for non-root: %v", name, err)
		}
	}
	denied := []string{"init", "mutate", ""}
	for _, name := range denied {
		cmd := &cobra.Command{Use: name}
		if err := requireAllowedInvocation(cmd); err == nil {
			t.Fatalf("command %q must require real root", name)
		}
	}
	if err := requireAllowedInvocation(nil); err == nil {
		t.Fatal("nil command must require real root")
	}
}

func TestConfigureNonRootRuntimeIgnoresOverrides(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "alp.yaml")
	content := []byte("key: canonical-key\ntargets:\n  - 192.0.2.1:7654\npbkdf2Iterations: 1234\nmockSuccess: true\nlevel: debug\n")
	if err := os.WriteFile(configPath, content, 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("KEY", "env-key")
	t.Setenv("MOCKSUCCESS", "true")
	t.Setenv("PBKDF2ITERATIONS", "999")
	t.Setenv("TARGET", "env-target")
	t.Setenv("TARGETS", "env-targets")
	t.Setenv("CONFIG", "/tmp/attacker-controlled.yaml")

	viper.Reset()
	viper.Set("key", "flag-key")
	viper.Set("config", "/tmp/attacker-controlled.yaml")
	viper.Set("mockSuccess", true)
	viper.Set("target", []string{"flag-target"})

	configureNonRootRuntime(configPath)

	if got := viper.GetString("config"); got != canonicalConfigPath && got != configPath {
		t.Fatalf("config path was not forced to canonical config: got %q", got)
	}
	if got := viper.GetString("key"); got != "canonical-key" {
		t.Fatalf("key override was not ignored: got %q", got)
	}
	if got := viper.GetBool("mockSuccess"); got {
		t.Fatal("mockSuccess must remain false for non-real-root invocations")
	}
	if got := viper.GetInt("pbkdf2Iterations"); got != 1234 {
		t.Fatalf("pbkdf2Iterations should come from canonical config: got %d", got)
	}
	targets := viper.GetStringSlice("targets")
	if len(targets) != 1 || targets[0] != "192.0.2.1:7654" {
		t.Fatalf("targets should come from canonical config: got %v", targets)
	}
	if got := viper.GetStringSlice("pamConfigFile"); len(got) != 0 {
		t.Fatalf("pamConfigFile must be cleared for non-root: got %v", got)
	}
}

func TestConfigureRootRuntimeHonorsOverrides(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "alp.yaml")
	if err := os.WriteFile(configPath, []byte("key: canonical-key\n"), 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("KEY", "env-key")
	viper.Reset()
	viper.Set("key", "flag-key")

	configureRootRuntime(configPath)

	if got := viper.GetString("key"); got != "flag-key" {
		t.Fatalf("real-root invocation should honor overrides: got %q", got)
	}
}
