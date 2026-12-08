# Logy

Logy is a configurable logging library for Go applications, with hierarchical
loggers, console and rotating file handlers, text and JSON output, contextual
fields, and integration with the standard `log` and `log/slog` packages.

## Installation

Go 1.27 or later is required.

```sh
go get go.codnect.io/logy
```

## Quick start

```go
package main

import (
    "errors"

    "go.codnect.io/logy"
)

func main() {
    logger := logy.New()
    logger.Info("server started on port {}", 8080)
    logger.Error("request failed", errors.New("connection reset"))
}
```

By default, Logy writes info and more severe records to stdout. File logging and
caller information are disabled. Console colors are detected automatically.

## Loggers and levels

- `New()` selects the calling package's logger.
- `Named("app/service")` selects a logger by name. Slash-separated names form a
  hierarchy. Empty names and empty path segments are rejected.
- `For[T]()` selects a logger named after a package-defined type.

Levels, from most severe to most verbose, are `LevelError`, `LevelWarn`,
`LevelInfo`, `LevelDebug`, and `LevelTrace`. Methods include `Error`, `Warn`,
`Info`, `Debug`, and `Trace`, plus their `Context` variants. `Enabled(level)`
checks the effective logger level; handlers can apply their own level filters.

`SetLevel` changes a logger's level and updates inheriting descendants. A later
`LoadConfig` reapplies configured levels. A child with no explicit level inherits
its nearest ancestor's level.

Each `{}` placeholder consumes one argument. Unmatched placeholders remain in
the message, surplus arguments are ignored, and a final `error` argument is
removed before substitution and recorded separately with a stack trace.

Convenience methods ignore handler errors. Use `Log` or `LogContext` to receive
the joined errors from handlers:

```go
if err := logger.Log(logy.LevelInfo, "job {} completed", jobID); err != nil {
    // Handle a failed output operation.
}
```

## Configuration

Start with `DefaultConfig()` when modifying the built-in defaults:

```go
cfg := logy.DefaultConfig()
cfg.Level = logy.LevelDebug
cfg.IncludeCaller = true
cfg.Package = map[string]*logy.PackageConfig{
    "example.com/app/storage": {Level: logy.LevelWarn},
}
if err := logy.LoadConfig(cfg); err != nil {
    panic(err)
}
```

A zero `Level` inherits the current top-level level. `IncludeCaller` is a bool
and is applied on every update; omitting it means false. Package configurations
replace the previous package configurations. A package can list `Handlers` and
set `UseParentHandlers` to combine them with inherited handlers; without a list,
it inherits its parent's handlers.

`Handlers` controls root routing:

- A nil map keeps the current root handlers.
- A non-nil map replaces the root handlers.
- An empty map removes all root handlers, while explicitly selected package
  handlers can still receive records.

Options can be supplied as typed values, pointers, or JSON/YAML-decoded maps.
Decoded maps merge onto the handler's previous options; unknown option fields,
unknown handler names, and duplicate names after trimming are errors. Nil handler
options are rejected.

Configuration uses kebab-case keys, for example `include-caller`,
`use-parent-handlers`, `file-name`, and `max-file-size`:

```yaml
level: DEBUG
include-caller: true
handlers:
  console:
    enabled: true
    target: stdout
    color: auto
```

Decode this into `logy.Config` with your JSON or YAML decoder, then call
`LoadConfig`. The package does not read configuration files automatically.

All options are decoded before handlers are configured. If applying options
fails, previously configured handlers are restored where a previous configuration
is known, and the global configuration remains unchanged. Handlers never
configured by `LoadConfig` have no rollback snapshot. Custom `Configure` methods
must leave their state unchanged on error and accept previously successful
options for rollback. External side effects cannot be undone automatically.
`Configure` may create loggers, but must not recursively call `LoadConfig`.

## Console output and colors

`ConsoleOptions` supports stdout, stderr, or discard output, level filtering, a
text pattern, and JSON output. To customize the console:

```go
opts := logy.DefaultConsoleOptions()
opts.Target = logy.TargetStderr
opts.Color = logy.ColorAlways
cfg := logy.DefaultConfig()
cfg.Handlers[logy.ConsoleHandlerName] = opts
if err := logy.LoadConfig(cfg); err != nil {
    panic(err)
}
```

Color modes are `ColorAuto` (the default), `ColorAlways`, and `ColorNever`, encoded
as `auto`, `always`, and `never` in configuration. `Auto` checks the selected output
stream. `Always` supports IDE Run consoles without terminal emulation, but also
writes ANSI escapes when console output is redirected. `NO_COLOR` disables console
colors in every mode; in auto mode, `FORCE_COLOR` overrides terminal detection.
JSON output and `FileHandler` output are never colored by these settings.

## Text and JSON formatting

`PatternFormatter` compiles a pattern once. Common verbs are:

| Verb | Output |
| --- | --- |
| `%d{layout}` | Timestamp using a Go time layout |
| `%p` | Level |
| `%c` | Abbreviated logger name |
| `%s` | Message |
| `%m` | Message, error, and stack trace |
| `%e` | Error |
| `%T` | Stack trace |
| `%F`, `%L`, `%M`, `%l` | Caller file, line, function, or location |
| `%i`, `%N` | Process ID or name |
| `%x`, `%x{key}` | All contextual values or one contextual value |
| `%X`, `%X{key}` | All contextual entries or one key/value entry |
| `%n`, `%%` | Newline or literal percent sign |

Enable JSON on a handler with `opts.JSON.Enabled = true`. `JSONOptions` supports
`ExcludedKeys`, `KeyOverrides`, `AdditionalFields`, and `ExcludedContextKeys`.
Keys must be valid and unique. Caller information retains method receivers, such
as `(*Service).Run`. Error rendering tolerates typed-nil values and panicking
`Error` methods.

## File output and rotation

```go
opts := logy.DefaultFileOptions()
opts.Enabled = true
opts.FilePath = "logs"
opts.FileName = "app.log"
opts.Rotation = logy.Rotation{
    Enabled: true,
    MaxFileSize: "10MB",
    MaxBackupIndex: 5,
    FileSuffix: ".2006-01-02",
}
cfg := logy.DefaultConfig()
cfg.Handlers[logy.FileHandlerName] = opts
if err := logy.LoadConfig(cfg); err != nil {
    panic(err)
}
defer logy.Close()
```

Files are opened for append with non-executable permissions. Disabled file
handlers do not create or hold a file. Rotation can be size-based, time-based,
or both. Size checks occur after writing a record, so the size limit is not a
hard cap. A zero `MaxBackupIndex` retains no size-based backups. `RotateOnStart`
rotates an existing non-empty file on the handler's first open.

Use one handler to manage a log file and its backups; concurrent external
rotation or multiple handlers for the same file are unsupported. `Close()`
closes registered handlers implementing `io.Closer` and returns joined close
errors. Reconfiguration can reopen a closed file handler.

## Custom handlers

Implement `Handler` and `Configure` for your options type:

```go
type Options struct {
    Enabled bool
}

// MyHandler implements IsLoggable(logy.Record),
// Handle(context.Context, logy.Record) error, and Configure(Options) error.
logy.Register[Options]("custom", handler)

cfg := logy.DefaultConfig()
cfg.Handlers["custom"] = Options{Enabled: true}
if err := logy.LoadConfig(cfg); err != nil {
    panic(err)
}
```

Names are trimmed and must be unique; duplicate, empty, and reserved names
panic. Registration alone does not attach a handler to a logger. Select it in
`Config.Handlers`, or explicitly in package routing. A package can route to a
registered handler using its constructor settings even before `LoadConfig`
configures that handler. Handlers must support concurrent logging and any
reconfiguration their application performs.

## Contextual fields

```go
ctx := logy.WithValue(context.Background(), "traceId", "abc")
ctx = logy.WithValues(ctx, map[string]any{"tenant": "acme", "attempt": 1})
logger.InfoContext(ctx, "request received")
```

Adding fields returns a new context without changing the parent. Fields retain
insertion order; map entries are added in sorted order. Values are pre-encoded
for text and JSON output. Text patterns use `%x`/`%X`; JSON emits a nested
`context` object. Access the collection with `ContextFieldsFrom(ctx)` and iterate
with `All()`.

## Standard-library integration

Call `SetDefault()` to route the default `log` and `log/slog` loggers through
Logy:

```go
logy.SetDefault()
slog.Info("request received", "traceId", "abc")
log.Print("background task started")
```

Records use the calling package's Logy configuration. The slog adapter supports
bound attributes, groups, level mapping, contextual fields, and error causes.
The standard log package retains its own formatting flags; use `log.SetFlags(0)`
if those prefixes are not desired inside the Logy message.

## Migration from the initial API

Use the module path `go.codnect.io/logy`. Handler output methods now take a
context explicitly: `Handle(context.Context, Record) error`. Configuration uses
`ConfigurableHandler[C]` and `Register[C]`; duplicate registration no longer
replaces a handler. Records use `Logger` instead of `LoggerName`, and the context
is passed to handlers and formatters rather than stored on the record.
`Caller.Function()` and `Caller.Dir()` replace the earlier `Name()` and `Path()`
accessors. Only console and file names are reserved; syslog is not a built-in
handler in this implementation.

## License

Logy is released under version 2.0 of the Apache License.
