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

package unikontainers

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
	"golang.org/x/sys/unix"
)

// A container whose monitor never started keeps the initial Pid -1 in its
// state, and a state saved without a pid reads back as 0. kill(2) treats
// both as process groups, so none of these may reach a signal.
var unknownMonitorPids = []int{-1, 0}

func unikontainerWithoutMonitor(t *testing.T, pid int) *Unikontainer {
	t.Helper()
	return &Unikontainer{
		State: &specs.State{
			ID:          "no-monitor",
			Bundle:      t.TempDir(),
			Pid:         pid,
			Annotations: map[string]string{annotHypervisor: "qemu"},
		},
		Spec:     &specs.Spec{Root: &specs.Root{Path: "rootfs"}, Linux: &specs.Linux{}},
		BaseDir:  t.TempDir(),
		UruncCfg: &UruncConfig{},
	}
}

func TestSignalWithoutMonitorPid(t *testing.T) {
	for _, pid := range unknownMonitorPids {
		u := unikontainerWithoutMonitor(t, pid)
		require.NoError(t, u.Signal(unix.SIGKILL), "pid %d", pid)
		require.NoError(t, u.Signal(unix.SIGTERM), "pid %d", pid)
	}
}

func TestKillWithoutMonitorPid(t *testing.T) {
	for _, pid := range unknownMonitorPids {
		u := unikontainerWithoutMonitor(t, pid)
		// The CRI shape: the container joins the pod's namespace by path.
		u.Spec.Linux.Namespaces = []specs.LinuxNamespace{
			{Type: specs.NetworkNamespace, Path: "/proc/self/ns/net"},
		}
		require.NoError(t, u.Kill(), "pid %d", pid)
	}
}

func TestIsRunningWithoutMonitorPid(t *testing.T) {
	for _, pid := range unknownMonitorPids {
		u := unikontainerWithoutMonitor(t, pid)
		require.False(t, u.isRunning(), "pid %d", pid)
	}
}

func TestDeleteWithoutMonitorPid(t *testing.T) {
	for _, pid := range unknownMonitorPids {
		u := unikontainerWithoutMonitor(t, pid)
		require.NoError(t, os.WriteFile(filepath.Join(u.BaseDir, stateFilename), []byte("{}"), 0o600))
		require.NoError(t, u.Delete(false), "pid %d", pid)
		_, err := os.Stat(u.BaseDir)
		require.True(t, os.IsNotExist(err), "pid %d: %s still exists", pid, u.BaseDir)
	}
}

func TestDeleteWithoutSandboxNetNs(t *testing.T) {
	u := unikontainerWithoutMonitor(t, -1)
	// The sandbox is gone, and its network namespace with it.
	u.Spec.Linux.Namespaces = []specs.LinuxNamespace{
		{Type: specs.NetworkNamespace, Path: filepath.Join(t.TempDir(), "gone")},
	}
	require.NoError(t, u.Delete(false))
	_, err := os.Stat(u.BaseDir)
	require.True(t, os.IsNotExist(err), "%s still exists", u.BaseDir)
}

func TestDeleteKeepsStateWhenNetworkCleanupFails(t *testing.T) {
	u := unikontainerWithoutMonitor(t, -1)
	// A namespace path with a comma is refused, so the network cleanup fails.
	nsPath := filepath.Join(t.TempDir(), "net,ns")
	require.NoError(t, os.WriteFile(nsPath, nil, 0o600))
	u.Spec.Linux.Namespaces = []specs.LinuxNamespace{
		{Type: specs.NetworkNamespace, Path: nsPath},
	}

	require.Error(t, u.Delete(false))
	_, err := os.Stat(u.BaseDir)
	require.NoError(t, err, "a failed delete must keep the state, so it can be retried")

	require.NoError(t, u.Delete(true))
	_, err = os.Stat(u.BaseDir)
	require.True(t, os.IsNotExist(err), "%s still exists after a forced delete", u.BaseDir)
}

// unikontainerWithMonitor returns a Unikontainer whose monitor is a sleep
// process, and a channel that is closed once that process has exited.
func unikontainerWithMonitor(t *testing.T, poststart specs.Hook) (*Unikontainer, <-chan struct{}) {
	t.Helper()
	monitor := exec.Command("sleep", "60")
	require.NoError(t, monitor.Start())
	exited := make(chan struct{})
	go func() {
		// Reap the process, so it does not linger as a zombie after a kill.
		_ = monitor.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = monitor.Process.Kill()
		<-exited
	})

	u := unikontainerWithoutMonitor(t, monitor.Process.Pid)
	// spt stops its monitor with a plain SIGKILL to the pid.
	u.State.Annotations[annotHypervisor] = "spt"
	u.UruncCfg.Monitors = map[string]types.MonitorConfig{"spt": {BinaryPath: "/bin/true"}}
	u.Spec.Hooks = &specs.Hooks{Poststart: []specs.Hook{poststart}}
	return u, exited
}

func TestExecutePoststartHooksStopsContainerOnFailure(t *testing.T) {
	u, exited := unikontainerWithMonitor(t, specs.Hook{Path: "/bin/sh", Args: []string{"sh", "-c", "exit 1"}})

	err := u.ExecutePoststartHooks()
	require.ErrorContains(t, err, "failed to execute Poststart hook")
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("the monitor is still running after a failed poststart hook")
	}
}

func TestExecutePoststartHooksKeepsContainerOnSuccess(t *testing.T) {
	u, exited := unikontainerWithMonitor(t, specs.Hook{Path: "/bin/sh", Args: []string{"sh", "-c", "exit 0"}})

	require.NoError(t, u.ExecutePoststartHooks())
	select {
	case <-exited:
		t.Fatal("the monitor exited after a successful poststart hook")
	case <-time.After(500 * time.Millisecond):
	}
}
