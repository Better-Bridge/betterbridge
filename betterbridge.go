package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/gateway"
	"github.com/Better-Bridge/betterbridge/gateway/bridgemap"
	"github.com/Better-Bridge/betterbridge/version"
	"github.com/google/gops/agent"
	prefixed "github.com/matterbridge/logrus-prefixed-formatter"
	"github.com/sirupsen/logrus"
)

const (
	defaultConfig = "betterbridge.toml"
	legacyConfig  = "matterbridge.toml"
)

var (
	flagConfig  = flag.String("conf", defaultConfig, "config file")
	flagDebug   = flag.Bool("debug", false, "enable debug")
	flagVersion = flag.Bool("version", false, "show version")
	flagGops    = flag.Bool("gops", false, "enable gops agent")
	flagNoColor = flag.Bool("nocolor", false, "disable colored logs")
)

func main() {
	flag.Parse()

	if *flagVersion {
		fmt.Printf("version: %s %s\n", version.Release, version.GitHash)
		return
	}

	rootLogger := setupLogger()
	logger := rootLogger.WithFields(logrus.Fields{"prefix": "main"})

	if *flagGops {
		err := agent.Listen(agent.Options{})
		if err != nil {
			logger.Errorf("Failed to start gops agent: %#v", err)
		} else {
			defer agent.Close()
		}
	}

	logger.Printf("Running version %s %s", version.Release, version.GitHash)

	if strings.Contains(version.Release, "-dev") {
		logger.Println("WARNING: THIS IS A DEVELOPMENT VERSION. Things may break.")
	}

	explicitConfig := false

	flag.Visit(func(f *flag.Flag) {
		if f.Name == "conf" {
			explicitConfig = true
		}
	})

	cfg := config.NewConfig(rootLogger, resolveConfigPath(logger, *flagConfig, explicitConfig))
	cfg.BridgeValues().General.Debug = *flagDebug

	// if logging to a file, ensure it is closed when the program terminates
	//nolint:errcheck
	defer func() {
		if f, ok := rootLogger.Out.(*os.File); ok {
			f.Sync()
			f.Close()
		}
	}()

	r, err := gateway.NewRouter(rootLogger, cfg, bridgemap.FullMap)
	if err != nil {
		logger.Fatalf("Starting gateway failed: %s", err)
	}

	err = r.Start()
	if err != nil {
		logger.Fatalf("Starting gateway failed: %s", err)
	}

	logger.Printf("Gateway(s) started successfully. Now relaying messages")

	select {}
}

// resolveConfigPath returns the config file to read. Without -conf it falls back to
// the old matterbridge.toml when betterbridge.toml doesn't exist.
func resolveConfigPath(logger *logrus.Entry, path string, explicit bool) string {
	if explicit {
		return path
	}

	_, err := os.Stat(legacyConfig)
	legacyExists := err == nil

	_, err = os.Stat(defaultConfig)
	if err == nil {
		if legacyExists {
			logger.Warnf("Using %s; %s is ignored", defaultConfig, legacyConfig)
		}

		return defaultConfig
	}

	if legacyExists {
		logger.Warnf("%s is deprecated, rename it to %s", legacyConfig, defaultConfig)

		return legacyConfig
	}

	return defaultConfig
}

// trimSourcePath returns a source path relative to the checkout, which is named
// after the new or the old project name.
func trimSourcePath(file string) string {
	for _, marker := range []string{"/betterbridge/", "/matterbridge/"} {
		if _, rest, found := strings.Cut(file, marker); found {
			return rest
		}
	}

	return file
}

func setupLogger() *logrus.Logger {
	logger := &logrus.Logger{
		Out: os.Stdout,
		Formatter: &prefixed.TextFormatter{
			PrefixPadding: 13,
			DisableColors: *flagNoColor,
		},
		Level: logrus.InfoLevel,
	}
	if *flagDebug || os.Getenv("DEBUG") == "1" {
		logger.SetReportCaller(true)
		logger.Formatter = &prefixed.TextFormatter{
			PrefixPadding: 13,
			DisableColors: *flagNoColor,
			FullTimestamp: false,

			CallerFormatter: func(function, file string) string {
				return fmt.Sprintf(" [%s:%s]", function, file)
			},
			CallerPrettyfier: func(f *runtime.Frame) (string, string) {
				filename := trimSourcePath(f.File)
				s := strings.Split(f.Function, ".")
				funcName := s[len(s)-1]

				return funcName, fmt.Sprintf("%s:%d", filename, f.Line)
			},
		}

		logger.Level = logrus.DebugLevel
		logger.WithFields(logrus.Fields{"prefix": "main"}).Info("Enabling debug logging.")
	}

	return logger
}
