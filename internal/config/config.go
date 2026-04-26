package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/viper"
	"go.yaml.in/yaml/v3"
)

type Rule struct {
	Pattern string            `yaml:"pattern" mapstructure:"pattern"`
	Run     string            `yaml:"run"     mapstructure:"run"`
	Cwd     string            `yaml:"cwd"     mapstructure:"cwd"`
	Env     map[string]string `yaml:"env"     mapstructure:"env"`
}

type Config struct {
	Debounce int    `yaml:"debounce" mapstructure:"debounce"`
	Rules    []Rule `yaml:"rules"    mapstructure:"rules"`
}

// CLIOverrides carries values from cobra flags that can supersede the yaml config.
type CLIOverrides struct {
	Pattern    string
	Run        string
	DebounceMs int
}

// Load reads watchrun.yaml (or cfgFile if non-empty) via viper, then applies
// cli overrides. If --pattern and --run are both set they replace all yaml rules.
func Load(cfgFile string, cli CLIOverrides) (*Config, error) {
	v := viper.New()
	v.SetDefault("debounce", 500)

	if cfgFile != "" {
		v.SetConfigFile(cfgFile)
	} else {
		v.SetConfigName("watchrun")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
	}

	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			return nil, fmt.Errorf("reading config: %w", err)
		}
		// No config file is fine when the caller supplies CLI flags.
	}

	// Start with viper's view of the world (handles defaults + file values for
	// scalar fields). env maps are re-populated below to preserve key case,
	// because viper normalises all keys to lowercase.
	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	// Re-read env maps directly from the raw YAML so that keys like GO_ENV are
	// not silently lowercased to go_env.
	if path := v.ConfigFileUsed(); path != "" {
		if err := restoreEnvCase(path, cfg); err != nil {
			return nil, err
		}
	}

	// CLI overrides applied last so they always win.
	if cli.DebounceMs > 0 {
		cfg.Debounce = cli.DebounceMs
	}

	if cli.Pattern != "" || cli.Run != "" {
		if cli.Pattern == "" || cli.Run == "" {
			return nil, fmt.Errorf("--pattern and --run must be used together")
		}
		cfg.Rules = []Rule{{Pattern: cli.Pattern, Run: cli.Run}}
	}

	return cfg, nil
}

// restoreEnvCase unmarshal the yaml file a second time using the standard yaml
// package (which preserves key case) and copies each rule's Env map back into
// cfg, overwriting the lowercased version produced by viper.
func restoreEnvCase(path string, cfg *Config) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading config file: %w", err)
	}

	var raw struct {
		Rules []struct {
			Env map[string]string `yaml:"env"`
		} `yaml:"rules"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parsing env maps: %w", err)
	}

	for i := range raw.Rules {
		if i >= len(cfg.Rules) {
			break
		}
		cfg.Rules[i].Env = raw.Rules[i].Env
	}
	return nil
}
