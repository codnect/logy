package logy

type RotationConfig struct {
	Enabled        bool   `json:"enabled" yaml:"enabled"`
	MaxFileSize    string `json:"max-file-size" yaml:"max-file-size"`
	MaxBackupIndex int    `json:"max-backup-index" yaml:"max-backup-index"`
	FileSuffix     string `json:"file-suffix" yaml:"file-suffix"`
	RotateOnBoot   bool   `json:"rotate-on-boot" yaml:"rotate-on-boot"`
}

type FileConfig struct {
	Name     string          `json:"name" yaml:"name"`
	Enabled  bool            `json:"enabled" yaml:"enabled"`
	Format   string          `json:"format" yaml:"format"`
	Path     string          `json:"path" yaml:"path"`
	Encoding string          `json:"encoding" yaml:"encoding"`
	Level    Level           `json:"level" yaml:"level"`
	Rotation *RotationConfig `json:"rotation" yaml:"rotation"`
}
