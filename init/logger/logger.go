package logger

import (
	"io"
	"log/slog"
	"os"

	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/fatedavi/be-saas-pos/init/config"
)

func Load(cfgMain config.Main) {
	cfg := cfgMain.Log
	var defaultWriter io.Writer
	defaultWriter = os.Stdout
	fileName := cfg.Directory
	if len(fileName) > 0 {
		defaultWriter = &lumberjack.Logger{
			Filename: fileName,
		}
	}

	opts := &slog.HandlerOptions{
		Level:     slog.Level(cfg.Level),
		AddSource: true,
	}
	logger := slog.New(slog.NewJSONHandler(defaultWriter, opts))

	slog.SetDefault(logger)
}
