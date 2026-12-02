package main

import (
	"codnect.io/logy/glog"
)

func main() {
	glog.LoadConfig(glog.DefaultConfig())
	log := glog.New()
	log.Info("Hello, World! {}", 31231)
	log.Debug("This is a debug message. {}", "additional info")
	log.Warn("This is a warning message.")
	log.Error("This is an error message.")
}
