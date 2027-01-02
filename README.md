<img width="130" height="150" alt="logy-logo" src="https://go.codnect.io/logy-logo.png" />

# Logy

[![Run Tests](https://github.com/codnect/logy/actions/workflows/logy.yaml/badge.svg?branch=main)](https://github.com/codnect/logy/actions/workflows/logy.yaml)
[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=codnect_logy&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=codnect_logy)
[![Coverage](https://sonarcloud.io/api/project_badges/measure?project=codnect_logy&metric=coverage)](https://sonarcloud.io/summary/new_code?id=codnect_logy)
[![Go Reference](https://pkg.go.dev/badge/go.codnect.io/logy.svg)](https://pkg.go.dev/go.codnect.io/logy)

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

## Benchmarks

Benchmarks comparing Logy with other Go logging libraries are available at [codnect/logy-benchmarks](https://github.com/codnect/logy-benchmarks).

## Documentation

Read the full documentation at [go.codnect.io/logy](https://go.codnect.io/logy).

## License

Logy is released under version 2.0 of the Apache License.
