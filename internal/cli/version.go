package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/1111mp/nestix/internal/launch"
	"golang.org/x/mod/semver"
	"gopkg.in/yaml.v3"
)

func preflight(actual string) error { return checkVersion(context.Background(), actual) }
func checkVersion(ctx context.Context, actual string) error {
	_, err := projectLayout(ctx, actual)
	return err
}

func projectLayout(ctx context.Context, actual string) (bool, error) {
	data, err := os.ReadFile("nestix.yaml")
	if err != nil {
		return false, err
	}
	version, modular, err := parseConfig(data)
	if err != nil {
		return false, err
	}
	// Ask Go for the selected module, including MVS upgrades and replacements.
	cmd := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-m", "-json", launch.Framework)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("resolve framework: %w; go get %s@%s", err, launch.Framework, version)
	}
	type module struct {
		Path, Version string
		Replace       *module
	}
	var selected module
	if err := json.Unmarshal(out, &selected); err != nil {
		return false, err
	}
	if selected.Replace != nil {
		selected = *selected.Replace
	}
	if actual != version || selected.Path != launch.Framework || selected.Version != version {
		return false, fmt.Errorf("version mismatch: nestix.yaml cliVersion=%s, CLI=%s, framework=%s@%s; align cliVersion, remove conflicting replacements and run:\ngo install %s/cmd/nestix@%s\ngo get %s@%s", version, actual, selected.Path, selected.Version, launch.Framework, version, launch.Framework, version)
	}
	return modular, nil
}

func parseConfig(data []byte) (string, bool, error) {
	var cfg struct {
		Version  string `yaml:"cliVersion"`
		Generate struct {
			Layout yaml.Node `yaml:"layout"`
		} `yaml:"generate"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return "", false, fmt.Errorf("nestix.yaml: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF || !semver.IsValid(cfg.Version) || semver.Canonical(cfg.Version) != cfg.Version {
		return "", false, fmt.Errorf("nestix.yaml: set cliVersion to one exact canonical version (e.g. v1.2.3)")
	}
	layout := cfg.Generate.Layout
	modular := layout.Value == "modular"
	if layout.Kind != 0 && (layout.ShortTag() != "!!str" || (!modular && layout.Value != "single")) {
		return "", false, fmt.Errorf("nestix.yaml: generate.layout must be single or modular, got %q", layout.Value)
	}
	return cfg.Version, modular, nil
}
