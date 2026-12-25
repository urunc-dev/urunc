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
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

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

// serveQMP answers one QMP client on ln and returns the last command it got.
func serveQMP(ln net.Listener) <-chan string {
	last := make(chan string, 1)
	go func() {
		cmd := map[string]string{}
		defer func() { last <- cmd["execute"] }()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		_, _ = io.WriteString(conn, `{"QMP": {}}`)
		dec := json.NewDecoder(conn)
		for dec.Decode(&cmd) == nil {
			_, _ = io.WriteString(conn, `{"return": {}}`)
		}
	}()
	return last
}

func TestSignalWithControlSocket(t *testing.T) {
	tests := []struct {
		name    string
		signal  unix.Signal
		status  specs.ContainerState
		guest   string
		listen  bool
		wantQMP string
	}{
		{"SIGTERM asks the guest", unix.SIGTERM, specs.StateRunning, "linux", true, "system_powerdown"},
		{"SIGTERM is forwarded when nothing listens", unix.SIGTERM, specs.StateRunning, "linux", false, ""},
		{"SIGTERM is forwarded before the start", unix.SIGTERM, specs.StateCreated, "linux", true, ""},
		{"SIGTERM is forwarded for other guests", unix.SIGTERM, specs.StateRunning, "freebsd", true, ""},
		{"SIGKILL is forwarded", unix.SIGKILL, specs.StateRunning, "linux", true, ""},
		{"SIGINT is forwarded", unix.SIGINT, specs.StateRunning, "linux", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.TempDir() can exceed the length limit of a unix socket path.
			dir, err := os.MkdirTemp("", "urunc")
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			socketPath := filepath.Join(dir, "qmp.sock")
			ln, err := net.Listen("unix", socketPath)
			require.NoError(t, err)
			last := serveQMP(ln)
			if !tt.listen {
				require.NoError(t, ln.Close())
			}

			monitor := exec.Command("sleep", "60")
			require.NoError(t, monitor.Start())
			u := unikontainerWithoutMonitor(t, monitor.Process.Pid)
			u.State.Status = tt.status
			u.State.Annotations[annotType] = tt.guest
			u.UruncCfg.Monitors = map[string]types.MonitorConfig{
				"qemu": {BinaryPath: "/qemu", SocketPath: socketPath},
			}

			require.NoError(t, u.Signal(tt.signal))

			wantSignal := tt.signal
			if tt.wantQMP != "" {
				require.FileExists(t, socketPath)
				// A forwarded SIGTERM would end the monitor before this SIGKILL.
				wantSignal = unix.SIGKILL
				require.NoError(t, monitor.Process.Signal(wantSignal))
			}
			_ = monitor.Wait()
			status, ok := monitor.ProcessState.Sys().(syscall.WaitStatus)
			require.True(t, ok)
			require.Equal(t, wantSignal, status.Signal())
			_ = ln.Close()
			require.Equal(t, tt.wantQMP, <-last)
		})
	}
}

func TestDeleteRemovesControlSocket(t *testing.T) {
	u := unikontainerWithoutMonitor(t, -1)
	u.UruncCfg.Monitors = map[string]types.MonitorConfig{"qemu": {SocketPath: "/tmp/qmp.sock"}}
	socketPath := filepath.Join(u.State.Bundle, monitorRootfsDirName, "tmp", "qmp.sock")
	require.NoError(t, os.MkdirAll(filepath.Dir(socketPath), 0o700))
	require.NoError(t, unix.Mknod(socketPath, unix.S_IFSOCK|0o600, 0))

	require.NoError(t, u.Delete(false))
	require.NoFileExists(t, socketPath)
}
