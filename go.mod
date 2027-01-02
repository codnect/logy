module go.codnect.io/logy

go 1.27.0

require github.com/stretchr/testify v1.12.1

require (
	github.com/stretchr/objx v0.9.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
)

retract (
	// Superseded by the redesigned v1.1.0 release.
	[v1.0.0, v1.0.2]
)
