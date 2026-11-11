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
	"os"

	"github.com/sirupsen/logrus"
	"github.com/urfave/cli/v3"
)

// execCommand handles exec for containers that urunc handed over to runc.
// The flags are the ones that the containerd shim passes to runc exec, so
// that its arguments are accepted. They are not used by urunc, since runc
// gets the original arguments.
var execCommand = &cli.Command{
	Name:         "exec",
	Usage:        "execute new process inside a container handed over to runc",
	ArgsUsage:    `<container-id> <command> [command options]  || -p process.json <container-id>`,
	StopOnNthArg: new(1),
	Flags: []cli.Flag{
		&cli.StringFlag{Name: "console-socket"},
		&cli.StringFlag{Name: "pidfd-socket"},
		&cli.StringFlag{Name: "process", Aliases: []string{"p"}},
		&cli.BoolFlag{Name: "detach", Aliases: []string{"d"}},
		&cli.StringFlag{Name: "pid-file"},
	},
	Action: func(_ context.Context, cmd *cli.Command) error {
		logrus.WithField("command", "EXEC").WithField("args", os.Args).Debug("urunc INVOKED")
		if err := checkArgs(cmd, 1, minArgs); err != nil {
			return err
		}

		// For a container that urunc handed over to runc, this execs runc
		// with the original arguments and does not return.
		if _, err := getUnikontainer(cmd); err != nil {
			return err
		}

		return errors.New("urunc containers do not support exec")
	},
}
