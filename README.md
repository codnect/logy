<img width="150" height="150" alt="logy-logo" src="https://go.codnect.io/logy-logo.png" />

# Logy

Logy is a fast, zero-dependency, and configurable logger for Go applications.
It supports hierarchical loggers, flexible handlers, text and JSON output,
contextual attributes, and standard library integration.

## Installation

To install Logy, run the following command:

```bash
go get -u go.codnect.io/logy
```

## Quick Start

Create a logger and write your first log message:

```go
package main

import "go.codnect.io/logy"

func main() {
	log := logy.New()
	log.Info("server started on port {}", 8080)
}
```

## Documentation

Read the full documentation at https://go.codnect.io/logy.

## License

Logy is released under version 2.0 of the Apache License.
