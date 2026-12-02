package logy

type Target int

const (
	TargetStderr Target = iota + 1
	TargetStdout
	TargetDiscard
)

type ConsoleConfig struct {
	Enabled bool   `json:"enabled" yaml:"enabled"`
	Target  Target `json:"target" yaml:"target"`
	Format  string `json:"format" yaml:"format"`
	Color   bool   `json:"color" yaml:"color"`
	Level   Level  `json:"level" yaml:"level"`
}
