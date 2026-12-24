// Copyright (c) 2023-2026, Nubificus LTD
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"errors"
	"io"
	"log/syslog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/sirupsen/logrus"
	lSyslog "github.com/sirupsen/logrus/hooks/syslog"
	m "github.com/urunc-dev/urunc/internal/metrics"
	"github.com/urunc-dev/urunc/pkg/unikontainers"

	"github.com/urfave/cli/v3"
)

const (
	specConfig = "config.json"
	usage      = `Open Container Initiative runtime

urunc is a command line client for running unikernel applications packaged according to
the Open Container Initiative (OCI) format and is a compliant implementation of the
Open Container Initiative specification.

Unikernel images are configured using bundles. A bundle for a unikernel is a directory
that includes a specification file named "` + specConfig + `" and a root filesystem.
The root filesystem contains the unikernel and any additional files required to run.

To start a new instance of a unikernel:

	# urunc run [ -b bundle ] <unikernel-id>

Where "<unikernel-id>" is your name for the instance of the unikernel that you
are starting. The name you provide for the unikernel instance must be unique on
your host. Providing the bundle directory using "-b" is optional. The default
value for "bundle" is the current directory.`
)

var version string

var metrics m.Writer

type FatalWriter struct {
	cliErrWriter io.Writer
}

func (f *FatalWriter) Write(p []byte) (n int, err error) {
	logrus.Error(string(p))
	if !logrusToStderr() {
		return f.cliErrWriter.Write(p)
	}
	return len(p), nil
}

func main() {
	root := "/run/urunc"
	cmd := &cli.Command{
		Name:    "urunc",
		Usage:   usage,
		Version: version,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "debug",
				Usage: "enable debug logging",
			},
			&cli.StringFlag{
				Name:  "log",
				Value: "",
				Usage: "set the log file to write urunc logs to (default is '/dev/stderr')",
			},
			&cli.StringFlag{
				Name:  "log-format",
				Value: "text",
				Usage: "set the log format ('text' (default), or 'json')",
			},
			&cli.StringFlag{
				Name:  "root",
				Value: root,
				Usage: "root directory for storage of container state (this should be located in tmpfs)",
			},
			&cli.BoolFlag{
				Name:  "systemd-cgroup",
				Usage: "enable systemd cgroup support, expects cgroupsPath to be of form \"slice:prefix:name\" for e.g. \"system.slice:runc:434234\"",
			},
			&cli.StringFlag{
				Name:  "rootless",
				Value: "auto",
				Usage: "ignore cgroup permission errors ('true', 'false', or 'auto')",
			},
		},
		Commands: []*cli.Command{
			createCommand,
			deleteCommand,
			execCommand,
			killCommand,
			monitorCommand,
			runCommand,
			psCommand,
			// specCommand,
			startCommand,
			// stateCommand,
		},
		Before: func(_ context.Context, cmd *cli.Command) (context.Context, error) {
			// "urunc monitor" runs inside the monitor rootfs and
			// never touches urunc's state directory, so it has no
			// root to resolve. Also the inherited XDG_RUNTIME_DIR
			// names a directory that does not exist in there, so
			// preparing it would fail the monitor.
			if !isMonitorInvocation(cmd) {
				if !cmd.IsSet("root") {
					xdgRuntimeDir := os.Getenv("XDG_RUNTIME_DIR")
					if xdgRuntimeDir != "" && ShouldHonorXDGRuntimeDir() {
						root := xdgRuntimeDir + "/urunc"
						if err := prepareXDGRuntimeDir(root); err != nil {
							return nil, err
						}
						if err := cmd.Set("root", root); err != nil {
							return nil, err
						}
					}
				}
				if err := reviseRootDir(cmd); err != nil {
					return nil, err
				}
			}
			cfgPath := unikontainers.ResolveUruncConfigPath()
			cfg, cfgErr := unikontainers.ParseLogMetricsConfig(cfgPath)
			err := configLogrus(cmd, cfg.Log)
			if err != nil {
				return nil, err
			}
			// A missing config is not fatal for log setup. Do not print it
			// while ps is writing the JSON that containerd reads from the
			// combined stdout and stderr streams.
			if cfgErr != nil && !psWritesJSON(os.Args) {
				logrus.Warnf("Failed to load urunc config from %s: %v. Using the default log and timestamp configuration.", cfgPath, cfgErr)
			}
			metrics, err = m.NewZerologMetrics(cfg.Timestamps.Enabled, cfg.Timestamps.Destination, "")
			if err != nil {
				logrus.Warnf("Metrics will be disabled: %v", err)
			}
			return nil, nil
		},
	}
	// If the command returns an error, cli takes upon itself to print
	// the error on cli.ErrWriter and exit.
	// Use our own writer here to ensure the log gets sent to the right location.
	cli.ErrWriter = &FatalWriter{cli.ErrWriter}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fatal(err)
	}
}

// reviseRootDir ensures that the --root option argument,
// if specified, is converted to an absolute and cleaned path,
// and that this path is sane.
func reviseRootDir(cmd *cli.Command) error {
	if !cmd.IsSet("root") {
		return nil
	}
	root, err := filepath.Abs(cmd.String("root"))
	if err != nil {
		return err
	}
	if root == "/" {
		// This can happen if --root argument is:
		//  - "" (i.e. empty);
		//  - "." (and the CWD is /);
		//  - "../../.." (enough to get to /);
		//  - "/" (the actual /).
		return errors.New("option --root argument should not be set to /")
	}

	return cmd.Set("root", root)
}

func configLogrus(cmd *cli.Command, cfg unikontainers.UruncLog) error {
	// Determine the highest log level between CLI flag and config (TRACE is 6, PANIC is 0)
	getLogLevel := func(levelStr, fallback string) (logrus.Level, error) {
		if levelStr == "" {
			levelStr = fallback
		}
		level, err := logrus.ParseLevel(levelStr)
		if err == nil {
			return level, nil
		}
		return logrus.ParseLevel(fallback)
	}

	cliLogLevelStr := "info"
	if cmd.Bool("debug") {
		cliLogLevelStr = "debug"
	}
	cliLogLevel, err := getLogLevel(cliLogLevelStr, "info")
	if err != nil {
		return err
	}

	cfgLogLevel, err := getLogLevel(cfg.Level, "info")
	if err != nil {
		return err
	}

	logLevel := max(cfgLogLevel, cliLogLevel)
	logrus.SetLevel(logLevel)

	// If loglevel is debug or lower, enable report caller with prettifier for text format
	if logLevel >= logrus.DebugLevel {
		logrus.SetReportCaller(true)
		// Shorten function and file names reported by the logger, by
		// trimming common "github.com/urunc-dev/urunc" prefix.
		// This is only done for text formatter
		_, file, _, _ := runtime.Caller(0)
		prefix := filepath.Dir(file) + "/"
		logrus.SetFormatter(&logrus.TextFormatter{
			CallerPrettyfier: func(f *runtime.Frame) (string, string) {
				function := strings.TrimPrefix(f.Function, prefix) + "()"
				fileLine := strings.TrimPrefix(f.File, prefix) + ":" + strconv.Itoa(f.Line)
				return function, fileLine
			},
		})
	}

	// Syslog hook if enabled
	if cfg.Syslog {
		hook, err := lSyslog.NewSyslogHook("", "", syslog.LOG_DEBUG, "")
		if err != nil {
			return err
		}
		logrus.AddHook(hook)
	}

	// Set log format
	switch f := cmd.String("log-format"); f {
	case "", "text":
		// do nothing, already set above if debug
	case "json":
		logrus.SetFormatter(new(logrus.JSONFormatter))
	default:
		return errors.New("invalid log-format: " + f)
	}

	// Log file output if set
	if file := cmd.String("log"); file != "" {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND|os.O_SYNC, 0o644)
		if err != nil {
			return err
		}
		logrus.SetOutput(f)
	}

	return nil
}

// psWritesJSON reports whether this invocation is `ps` with JSON output.
// containerd reads that output from stdout and stderr together.
func psWritesJSON(args []string) bool {
	sawPS := false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !sawPS {
			if arg == "ps" {
				sawPS = true
			}
			continue
		}
		switch arg {
		case "--format=json", "-f=json":
			return true
		case "--format", "-f":
			if i+1 < len(args) && args[i+1] == "json" {
				return true
			}
		}
	}
	return false
}
