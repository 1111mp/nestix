package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/1111mp/gin-app/internal/launch"
	"golang.org/x/mod/semver"
	"gopkg.in/yaml.v3"
)

func preflight(actual string) error { return checkVersion(context.Background(), actual) }
func checkVersion(ctx context.Context, actual string) error {
	data, err := os.ReadFile("ginapp.yaml")
	if err != nil {
		return err
	}
	var cfg struct {
		Version string `yaml:"cliVersion"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return fmt.Errorf("ginapp.yaml: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF || !semver.IsValid(cfg.Version) || semver.Canonical(cfg.Version) != cfg.Version {
		return fmt.Errorf("ginapp.yaml: set cliVersion to one exact canonical version (e.g. v1.2.3)")
	}
	// Ask Go for the selected module, including MVS upgrades and replacements.
	cmd := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-m", "-json", launch.Framework)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("resolve framework: %w; go get %s@%s", err, launch.Framework, cfg.Version)
	}
	type module struct {
		Path, Version string
		Replace       *module
	}
	var selected module
	if err := json.Unmarshal(out, &selected); err != nil {
		return err
	}
	if selected.Replace != nil {
		selected = *selected.Replace
	}
	if actual != cfg.Version || selected.Path != launch.Framework || selected.Version != cfg.Version {
		return fmt.Errorf("version mismatch: ginapp.yaml cliVersion=%s, CLI=%s, framework=%s@%s; align cliVersion, remove conflicting replacements and run:\ngo install %s/cmd/ginapp@%s\ngo get %s@%s", cfg.Version, actual, selected.Path, selected.Version, launch.Framework, cfg.Version, launch.Framework, cfg.Version)
	}
	return nil
}
