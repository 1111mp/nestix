package cli

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/format"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/1111mp/nestix/internal/launch"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

//go:embed templates/*/*.tmpl
var templates embed.FS

var (
	packageName = regexp.MustCompile("^[a-z][a-z0-9_]*$")
	projectName = regexp.MustCompile("^[a-z][a-z0-9_]*(-[a-z0-9_]+)*$")
)

func reservedName(name string) bool {
	return !filepath.IsLocal(name) || token.Lookup(name).IsKeyword() ||
		name == "main" || name == "testdata" || name == "vendor" || name == "nestix"
}

func validateProjectName(name string) error {
	if !projectName.MatchString(name) || reservedName(name) {
		return fmt.Errorf("invalid name %q: use a lowercase project name (single hyphens allowed).\n  Try: nestix new nestix-app", name)
	}
	return nil
}

func validatePackageName(name string) error {
	if !packageName.MatchString(name) || reservedName(name) {
		return fmt.Errorf("invalid name %q: use a lowercase Go package name without hyphens.\n  Try: nestix g module users", name)
	}
	return nil
}

func available(dir, example string) error {
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("conflict: %s already exists. Choose a different name.\n  Try: %s", dir, example)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func renderFiles(kind string, data any, files map[string]string) error {
	set, err := template.ParseFS(templates, "templates/"+kind+"/*.tmpl")
	if err != nil {
		return err
	}
	for _, t := range set.Templates() {
		var buf bytes.Buffer
		if err := t.Execute(&buf, data); err != nil {
			return err
		}
		src, err := format.Source(buf.Bytes())
		if err != nil {
			return fmt.Errorf("%s: %w", t.Name(), err)
		}
		files[strings.TrimSuffix(t.Name(), ".tmpl")] = string(src)
	}
	return nil
}

// Claim a new directory exclusively. Never merge into an existing project,
// even when it contains only some of the requested files.
func createFiles(dir string, files map[string]string) error {
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	for name, data := range files {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		_, err = f.WriteString(data)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}

func newProject(name, version string) error {
	if err := validateProjectName(name); err != nil {
		return err
	}
	if err := available(name, "nestix new "+name+"-2"); err != nil {
		return err
	}
	if !semver.IsValid(version) || semver.Canonical(version) != version {
		return fmt.Errorf("install a versioned CLI: go install %s/cmd/nestix@<version>", launch.Framework)
	}
	files := map[string]string{
		"go.mod":      fmt.Sprintf("module %s\n\ngo 1.26.4\n\nrequire %s %s\n", name, launch.Framework, version),
		"nestix.yaml": "cliVersion: " + version + "\n",
		".gitignore":  "/.nestix/\n/bin/\n",
	}
	if err := renderFiles("project", nil, files); err != nil {
		return err
	}
	// Resolve dependencies before publishing anything in the user's directory.
	tmp, err := os.MkdirTemp("", "nestix-new-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, name)
	if err := createFiles(stage, files); err != nil {
		return err
	}
	resolving()
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = stage
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go mod tidy: %w", err)
	}
	for _, file := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join(stage, file))
		if err != nil {
			return err
		}
		files[file] = string(data)
	}
	if err := createFiles(name, files); err != nil {
		return err
	}
	created(name, fmt.Sprintf(`  cd %s
  nestix dev

No routes yet (404). Open another terminal in %s and run:
  nestix g module users`, name, name))
	return nil
}

type moduleData struct{ Name, Model, Label, Code, ID string }

func newModule(name, version string) error {
	if err := validatePackageName(name); err != nil {
		return err
	}
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		return err
	}
	if err := preflight(version); err != nil {
		return err
	}
	if err := os.Mkdir("internal", 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if info, err := os.Lstat("internal"); err != nil || !info.IsDir() {
		return errors.New("expected directory internal")
	}
	dir := filepath.Join("internal", name)
	if err := available(dir, "nestix g module "+name+"2"); err != nil {
		return err
	}
	data := moduleData{name, "Record", name, strings.ToUpper(name), name[:1] + "1"}
	if name == "users" {
		data.Model, data.Label, data.Code = "User", "user", "USER"
	}
	files := make(map[string]string)
	if err := renderFiles("module", data, files); err != nil {
		return err
	}
	if err := createFiles(dir, files); err != nil {
		return err
	}
	created(dir, fmt.Sprintf(`  In app.module.go, add this import:
    import %q
  Add %s.Module to AppModule.Imports.`, modfile.ModulePath(mod)+"/internal/"+name, name))
	return nil
}
