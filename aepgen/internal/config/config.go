// Package config loads optional aepgen.yaml configuration files for
// multi-target generation workflows.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"gopkg.in/yaml.v3"
)

// File represents an optional aepgen.yaml configuration file.
type File struct {
	Spec       string   `yaml:"spec"`
	ServerURL  string   `yaml:"server_url,omitempty"`
	PathPrefix string   `yaml:"path_prefix,omitempty"`
	Targets    []Target `yaml:"targets"`
}

// Target configures one output target in aepgen.yaml.
type Target struct {
	Lang            string `yaml:"lang"`
	Out             string `yaml:"out"`
	Module          string `yaml:"module,omitempty"`
	Package         string `yaml:"package,omitempty"`
	Provider        string `yaml:"provider,omitempty"`
	RegistryAddress string `yaml:"registry_address,omitempty"`
	GoSDKModule     string `yaml:"go_sdk_module,omitempty"`
	Version         string `yaml:"version,omitempty"`
}

// ToGenOptions converts a Target entry to gen.Options.
func (t Target) ToGenOptions() gen.Options {
	return gen.Options{
		Module:          t.Module,
		Package:         t.Package,
		Provider:        t.Provider,
		RegistryAddress: t.RegistryAddress,
		GoSDKModule:     t.GoSDKModule,
		Version:         t.Version,
	}
}

// Load reads and validates an aepgen.yaml file from disk. Relative spec and
// output paths are resolved relative to the config file's directory.
func Load(path string) (*File, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config %q: %w", path, err)
	}
	var cfg File
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config %q: %w", path, err)
	}
	if cfg.Spec == "" {
		return nil, fmt.Errorf("config %q: spec is required", path)
	}
	if len(cfg.Targets) == 0 {
		return nil, fmt.Errorf("config %q: at least one target is required", path)
	}
	baseDir := filepath.Dir(path)
	if !filepath.IsAbs(cfg.Spec) && !isURL(cfg.Spec) {
		cfg.Spec = filepath.Join(baseDir, cfg.Spec)
	}
	for i := range cfg.Targets {
		if cfg.Targets[i].Lang == "" {
			return nil, fmt.Errorf("config %q: targets[%d].lang is required", path, i)
		}
		if cfg.Targets[i].Out == "" {
			return nil, fmt.Errorf("config %q: targets[%d].out is required", path, i)
		}
		if !filepath.IsAbs(cfg.Targets[i].Out) {
			cfg.Targets[i].Out = filepath.Join(baseDir, cfg.Targets[i].Out)
		}
	}
	return &cfg, nil
}

func isURL(s string) bool {
	return len(s) > 7 && (s[:7] == "http://" || (len(s) > 8 && s[:8] == "https://"))
}
