package logy

type Config struct {
	Level         string         `json:"level" yaml:"level"`
	IncludeCaller bool           `json:"include-caller" yaml:"include-caller"`
	Console       *ConsoleConfig `json:"console" yaml:"console"`
	File          *FileConfig    `json:"file" yaml:"file"`
}
