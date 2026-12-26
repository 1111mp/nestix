# Nestix

[中文](README.zh-CN.md) · [Migrating a preview project (中文)](docs/guides/getting-started.md#从旧预览版迁移到-nestix) · [Getting started (中文)](docs/guides/getting-started.md) · [Examples](examples/README.md) · [Architecture](docs/architecture/A07.md) · [Release checklist](docs/release.md)

Nestix is a Go framework built on Gin and Uber Fx. Applications declare modules, services and controllers in Go. The CLI checks dependency visibility and generates wiring for annotated GET, POST, PUT and DELETE handlers. Generated files stay under the application's ignored `.nestix/` directory.

Register types or constructors explicitly in `Module`. Scaffolded modules opt into package-local discovery with `@Discover`. Mark dependencies with `inject:""`. See the [migration guide](docs/guides/getting-started.md#从手写构造迁移).

## Run your first API

The development snapshot is **unpublished**. On macOS or Linux, use Go 1.26.4+, Make, Python 3 and a POSIX shell. From this repository's root, choose one path.

- **Build your own API** with the [step-by-step guide](docs/guides/getting-started.md). Run the following once, then [import users in app.module.go](docs/guides/getting-started.md#显式接入-users) before starting `nestix dev`.

~~~sh
make try
cd "$HOME/nestix-try/shop"
. ../activate
nestix g module users
~~~

- **Explore [eight runnable examples](examples/README.md)** from Hello World to a JSON CRUD API. Try `(cd examples/01-hello-world && go test ./...)` before installing the CLI. Run `make examples` for end-to-end checks.
- **Run the [two-module shop](examples/08-shop/README.md)** to see how orders injects the interface exported by users. To run the disposable regression suite instead, execute `GOWORK=off go mod download` and then `make shop` in the repository. This also needs Git, zip and loopback networking.

`make try` installs a versioned CLI and creates a project in a fresh directory. Keep the adjacent cache and tools. For a published release, follow the [pinned installation steps](docs/guides/getting-started.md#从已发布版本安装和创建) once the version is available.

[Platform status](docs/reports/T11.md) · Windows amd64 has only been cross-compiled. Native Delve checks on Intel macOS and Linux amd64 are pending. See the [experimental PowerShell instructions](docs/guides/getting-started.md#windows-powershell-本地体验实验性).

## Repository map

| Path | Purpose |
| --- | --- |
| Root and `route/` | Application API, module declarations and HTTP contracts |
| `cmd/nestix/`, `internal/cli/` | CLI entry, scaffolding and commands |
| `internal/compiler/` | Module graph, diagnostics and code generation |
| `internal/runtime/`, `internal/adapter/gin/` | Fx lifecycle and Gin request handling |
| `internal/watcher/`, `internal/launch/` | File watching and process handoff |
| `examples/` | Eight standalone Go modules |
| `tests/` | Import boundaries and integration checks |

Run `make check` for vet, race detection, the full test suite and module consistency. `make build` compiles a local CLI to `bin/nestix`. Scaffolding requires a versioned installation.

The [former application template](https://github.com/1111mp/nestix/tree/template) lives on its own branch. See [T09](docs/reports/T09.md) for the test migration and recovery procedure.
