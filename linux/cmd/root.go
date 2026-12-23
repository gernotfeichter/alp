/*
Copyright © 2023 Gernot Feichter

This program is free software; you can redistribute it and/or
modify it under the terms of the GNU General Public License
as published by the Free Software Foundation; either version 2
of the License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program. If not, see <http://www.gnu.org/licenses/>.
*/
package cmd

import (
	"fmt"
	"os"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const canonicalConfigPath = "/etc/alp/alp.yaml"

var (
	cfgFile string

	// Indirections for tests: a setgid wrapper changes the effective group,
	// while a setuid-root binary changes the effective user. Neither is a
	// real-root invocation and neither may be trusted with config overrides.
	getuid  = os.Getuid
	geteuid = os.Geteuid
)

// isRealRoot reports whether the process was invoked by real root. A setgid
// PAM wrapper gives the process an effective group only; it must not be
// treated as a trusted administrator.
func isRealRoot() bool {
	return getuid() == 0 && geteuid() == 0
}

// nonRootCommandAllowed is the allow-list for invocations that are not real
// root. PAM consumers only need "auth"; "version" and shell completions are
// harmless. Every other subcommand mutates or inspects privileged state and
// requires real root.
func nonRootCommandAllowed(cmd *cobra.Command) bool {
	if cmd == nil {
		return false
	}
	switch cmd.Name() {
	case "auth", "version", "help", "completion":
		return true
	default:
		return false
	}
}

func requireAllowedInvocation(cmd *cobra.Command) error {
	if isRealRoot() || nonRootCommandAllowed(cmd) {
		return nil
	}
	if cmd == nil {
		return requireRealRootAction("root")
	}
	return requireRealRootAction(cmd.Name())
}

func requireRealRootAction(action string) error {
	if isRealRoot() {
		return nil
	}
	return fmt.Errorf(
		"alp %s requires real root (uid and euid must be 0); setgid/unprivileged invocations are limited to the fixed auth flow",
		action,
	)
}

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "alp",
	Short: "alp - android-linux-pam",
	Long: `Alp is a convenient - yet secure - authentication method that lets you use your android device as a key for your linux machine.

To be able to use this, you will also need to use the android counterpart - See:

https://github.com/gernotfeichter/alp
`,
	PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
		return requireAllowedInvocation(cmd)
	},
	Run: func(_ *cobra.Command, _ []string) {
		log.Fatal("You invoked alp without a sub-command like auth or init, this has no use! The root cmd is only used internally to handle persistent flags")
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	// Here you will define your flags and configuration settings.
	// Cobra supports persistent flags, which, if defined here,
	// will be global for your application.
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", canonicalConfigPath, "config file in YAML format")
	rootCmd.PersistentFlags().StringP("level", "l", "info", "Log Level (panic|fatal|error|warn|info|debug|trace)")

	viper.BindPFlags(rootCmd.PersistentFlags())
}

// initConfig reads in config file and ENV variables if set. For non-real-root
// invocations (notably the setgid PAM wrapper), caller-controlled config paths,
// environment variables and flag overrides are ignored before Viper sees them.
func initConfig() {
	if isRealRoot() {
		configureRootRuntime(cfgFile)
		return
	}
	configureNonRootRuntime(canonicalConfigPath)
}

func configureRootRuntime(configPath string) {
	viper.AutomaticEnv()
	viper.SetConfigFile(configPath)
	if err := viper.ReadInConfig(); err == nil {
		applyLogLevel()
		log.Debugf("running as real root: env/CLI overrides honored; using config file %s", viper.ConfigFileUsed())
	} else {
		applyLogLevel()
		log.Warnf("running as real root: could not read config file '%s': %s", configPath, err)
	}
}

func configureNonRootRuntime(configPath string) {
	// Reset removes flag bindings, explicit overrides and AutomaticEnv state,
	// so no caller-controlled security setting can take precedence over the
	// root-managed canonical config.
	viper.Reset()
	viper.SetConfigFile(configPath)
	configReadErr := viper.ReadInConfig()

	// Re-establish compiled-in safe defaults. Values from the canonical config
	// still take precedence over defaults, but never over an explicit Set.
	viper.SetDefault("config", configPath)
	viper.SetDefault("level", "info")
	viper.SetDefault("timeout", 40*time.Second)
	viper.SetDefault("responseTimeoutDelta", 7*time.Second)
	viper.SetDefault("refreshInterval", 1*time.Second)
	viper.SetDefault("retryOnEOFInterval", 3*time.Second)
	viper.SetDefault("pbkdf2Iterations", 15000)
	viper.SetDefault("mockSuccess", false)

	// These must never be influenced by a caller or by config content.
	viper.Set("config", configPath)
	viper.Set("mockSuccess", false)
	// init/pamConfigFile is unreachable for non-root callers, but clearing the
	// key documents that no caller-supplied PAM target can survive this path.
	viper.Set("pamConfigFile", []string{})
	applyLogLevel()

	if configReadErr == nil {
		log.Debugf("running as non-real-root/setgid context: env/CLI overrides ignored; using canonical config %s", viper.ConfigFileUsed())
	} else {
		log.Warnf("running as non-real-root/setgid context: env/CLI overrides ignored; could not read canonical config %s: %s", configPath, configReadErr)
	}
}

func applyLogLevel() {
	// Match the formatter used by ini.Init so early config messages look the
	// same as regular command output.
	log.SetFormatter(&log.TextFormatter{
		ForceColors:      true,
		DisableTimestamp: true,
	})
	log.SetOutput(os.Stdout)
	level, err := log.ParseLevel(viper.GetString("level"))
	if err != nil {
		log.Warnf("invalid log level %q, using info", viper.GetString("level"))
		level = log.InfoLevel
	}
	log.SetLevel(level)
}
