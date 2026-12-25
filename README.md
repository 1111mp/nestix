# gin-app

[中文](README.zh-CN.md) · [Getting started (中文)](docs/getting-started.md) · [Architecture](docs/architecture/A07.md)

gin-app is a Go framework built on Gin and Uber Fx. Applications declare modules, services and controllers in Go. The CLI checks dependency visibility and generates wiring for annotated GET handlers. Generated files stay under the application's ignored `.ginapp/` directory.

New modules use `@Discover` to register `@Provider` and `@Controller` types in the module package. Mark dependencies with `inject:""`. Existing modules keep explicit registration until they opt in. See the [migration guide](docs/getting-started.md#从手写构造迁移).

## Try the development version

For the experimental Windows PowerShell workflow, see [T08c](docs/architecture/T08c.md) and the [guide](docs/getting-started.md). Native Windows verification is pending.

Use Go 1.26.4 or newer, Git, Make, zip, Python 3 and a POSIX shell. Allow loopback connections. The current test version is unpublished.

For a persistent project, run `make try` in the framework repository. It creates `~/ginapp-try/shop` with an isolated CLI and module cache next to it. Follow the [guide](docs/getting-started.md) to resume in a new terminal.

For an automated, disposable test, run

~~~sh
GOWORK=off go mod download
GOWORK=off go mod tidy -diff
make shop
~~~

This installs a pinned CLI through a temporary local Go proxy, creates a shop, adds users and orders, exercises live reload and tests the standalone binary. The temporary project is removed on exit. See [the guide](docs/getting-started.md) for the manual workflow.

## Repository map

| Path | Purpose |
| --- | --- |
| Root and `route/` | Application API, module declarations and HTTP contracts |
| `cmd/ginapp/`, `internal/cli/` | CLI entry, scaffolding and commands |
| `internal/compiler/` | Module graph, diagnostics and code generation |
| `internal/runtime/`, `internal/adapter/gin/` | Fx lifecycle and Gin request handling |
| `internal/watcher/`, `internal/launch/` | File watching and process handoff |
| `tests/` | Import boundaries and the standalone shop application |

Run `make check` for vet, race detection, the full test suite and module consistency. `make build` compiles a local CLI to `bin/ginapp`. Scaffolding requires a versioned installation.

The [former application template](https://github.com/1111mp/gin-app/tree/template) lives on its own branch. See [T09](docs/architecture/T09.md) for the test migration and recovery procedure.
