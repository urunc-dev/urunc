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
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/sirupsen/logrus"
	"github.com/urfave/cli/v3"

	"github.com/urunc-dev/urunc/pkg/unikontainers"
)

var deleteCommand = &cli.Command{
	Name:  "delete",
	Usage: "delete any resources held by the container often used with detached container",
	ArgsUsage: `<container-id>

Where "<container-id>" is the name for the instance of the container.

EXAMPLE:
For example, if the container id is "ubuntu01" and urunc list currently shows the
status of "ubuntu01" as "stopped" the following will delete resources held for
"ubuntu01" removing "ubuntu01" from the urunc list of containers:

	# urunc delete ubuntu01`,
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:    "force",
			Aliases: []string{"f"},
			Usage:   "Forcibly deletes the container if it is still running (uses SIGKILL)",
		},
	},
	Action: func(_ context.Context, cmd *cli.Command) error {
		runtime.GOMAXPROCS(1)
		runtime.LockOSThread()
		logrus.WithField("command", "DELETE").WithField("args", os.Args).Debug("urunc INVOKED")
		if err := checkArgs(cmd, 1, exactArgs); err != nil {
			return err
		}

		// get Unikontainer data from state.json
		unikontainer, err := getUnikontainer(cmd)
		if err != nil {
			// The state exists, so the container may still be running. Removing the
			// state here would leave its monitor running with nothing tracking it.
			if errors.Is(err, unikontainers.ErrBundleSpec) {
				return err
			}
			if errors.Is(err, os.ErrNotExist) {
				containerID := cmd.Args().First()
				if containerID == "" {
					return ErrEmptyContainerID
				}
				rootDir := cmd.String("root")
				containerDir := filepath.Join(rootDir, containerID)
				e := os.RemoveAll(containerDir)
				if e != nil {
					logrus.Errorf("remove %s: %v", containerDir, e)
				}
				if cmd.Bool("force") {
					return nil
				}

				return fmt.Errorf("container %s does not exist: %w", containerID, err)
			}
			return err
		}
		force := cmd.Bool("force")
		if force {
			err := unikontainer.Kill()
			if err != nil {
				return err
			}
		}
		err = unikontainer.Delete(force)
		if err != nil {
			return err
		}

		// As the OCI runtime spec requires, a failing poststop hook
		// does not fail the delete.
		err = unikontainer.ExecuteHooks("Poststop")
		if err != nil {
			logrus.Warnf("failed to execute poststop hooks: %v", err)
		}

		return nil
	},
}
