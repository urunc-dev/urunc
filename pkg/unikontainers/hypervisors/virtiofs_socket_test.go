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

package hypervisors

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

func TestWaitForUnixSocketSucceedsWhenSocketAppears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vhostqemu")

	done := make(chan net.Listener, 1)
	go func() {
		time.Sleep(40 * time.Millisecond)
		ln, err := net.Listen("unix", path)
		if err != nil {
			done <- nil
			return
		}
		done <- ln
	}()

	err := waitForUnixSocket(path, time.Second)
	ln := <-done
	if ln != nil {
		t.Cleanup(func() { _ = ln.Close() })
	}
	require.NoError(t, err)
	require.NotNil(t, ln)
}

func TestWaitForUnixSocketTimesOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	err := waitForUnixSocket(path, 40*time.Millisecond)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "timed out waiting for virtiofs socket")
}

func TestWaitForUnixSocketIgnoresRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-socket")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))

	err := waitForUnixSocket(path, 40*time.Millisecond)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "path is not a socket")
}

func TestPreExecSkipsWaitWithoutVirtiofs(t *testing.T) {
	q := &Qemu{binary: QemuBinary, binaryPath: testQemuBinary}
	ch := &CloudHypervisor{}

	require.NoError(t, q.PreExec(types.ExecArgs{Sharedfs: types.SharedfsParams{Type: "9pfs"}}))
	require.NoError(t, ch.PreExec(types.ExecArgs{}))
}
