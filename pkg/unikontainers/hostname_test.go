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
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func hostnameMount(t *testing.T, content string) specs.Mount {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hostname")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return specs.Mount{Destination: "/etc/hostname", Type: "bind", Source: path, Options: []string{"rbind", "ro"}}
}

func TestGuestHostname(t *testing.T) {
	t.Parallel()

	t.Run("the spec's hostname", func(t *testing.T) {
		t.Parallel()
		spec := &specs.Spec{Hostname: "box", Mounts: []specs.Mount{hostnameMount(t, "other\n")}}
		assert.Equal(t, "box", guestHostname(spec))
	})

	// containerd sets spec.Hostname for the pause container only; a pod's
	// application container carries the name in the /etc/hostname mount.
	t.Run("the /etc/hostname mount when the spec has none", func(t *testing.T) {
		t.Parallel()
		spec := &specs.Spec{Mounts: []specs.Mount{hostnameMount(t, "nginx-7d9f8b6c5-x2k4p\n")}}
		assert.Equal(t, "nginx-7d9f8b6c5-x2k4p", guestHostname(spec))
	})

	t.Run("only the first line of the file", func(t *testing.T) {
		t.Parallel()
		spec := &specs.Spec{Mounts: []specs.Mount{hostnameMount(t, "  pod-a  \npod-b\n")}}
		assert.Equal(t, "pod-a", guestHostname(spec))
	})

	t.Run("no hostname and no mount", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, "", guestHostname(&specs.Spec{}))
	})

	t.Run("a mount whose file is gone", func(t *testing.T) {
		t.Parallel()
		m := specs.Mount{Destination: "/etc/hostname", Source: filepath.Join(t.TempDir(), "missing")}
		assert.Equal(t, "", guestHostname(&specs.Spec{Mounts: []specs.Mount{m}}))
	})

	// The spec picks the source of the mount. A FIFO there must not block
	// the open.
	t.Run("a mount whose source is a FIFO", func(t *testing.T) {
		t.Parallel()
		fifo := filepath.Join(t.TempDir(), "hostname")
		require.NoError(t, unix.Mkfifo(fifo, 0o600))
		m := specs.Mount{Destination: "/etc/hostname", Source: fifo}
		assert.Equal(t, "", guestHostname(&specs.Spec{Mounts: []specs.Mount{m}}))
	})

	t.Run("an invalid name is dropped", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, "", guestHostname(&specs.Spec{Hostname: "pod.example.com"}))
		long := strings.Repeat("h", 300)
		assert.Equal(t, "", guestHostname(&specs.Spec{Mounts: []specs.Mount{hostnameMount(t, long)}}))
	})
}

// Not parallel: the hook reads the global logger.
func TestGuestHostnameLogsARejectedName(t *testing.T) {
	hook := test.NewGlobal()
	t.Cleanup(hook.Reset)

	assert.Equal(t, "", guestHostname(&specs.Spec{Hostname: "pod.example.com"}))
	entry := hook.LastEntry()
	require.NotNil(t, entry)
	assert.Equal(t, logrus.WarnLevel, entry.Level)
	assert.Equal(t, "pod.example.com", entry.Data["hostname"])

	hook.Reset()
	assert.Equal(t, "box", guestHostname(&specs.Spec{Hostname: "box"}))
	assert.Nil(t, hook.LastEntry())
}
