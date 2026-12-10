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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCapVCPUs checks that the vCPU count stays between 1 and both maximums.
func TestCapVCPUs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		n          uint
		monitorMax uint
		guestMax   uint
		want       uint
	}{
		{"below both maximums", 4, 255, 1024, 4},
		{"at both maximums", 32, 32, 32, 32},
		{"above the monitor maximum", 64, 32, 1024, 32},
		{"above the guest maximum", 4, 255, 1, 1},
		{"above the arm64 Hermit maximum", 32, 512, 16, 16},
		{"zero", 0, 255, 1024, 1},
		{"single vCPU monitor", 8, 1, 1024, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, capVCPUs(tt.n, tt.monitorMax, tt.guestMax))
		})
	}
}

// TestMonitorSpecVCPUs checks that the vCPU count in monitor.json reaches the
// monitor arguments.
func TestMonitorSpecVCPUs(t *testing.T) {
	t.Parallel()

	u, rootfsParams := newTestUnikontainer(t, testSpec(), monitorResources{VCPUs: 4})
	// default_vcpus differs from the expected count, so the count can only
	// come from monitor.json.
	u.State.Annotations = map[string]string{annotHypervisor: "qemu"}
	qemu := u.UruncCfg.Monitors["qemu"]
	qemu.DefaultVCPUs = 8
	u.UruncCfg.Monitors["qemu"] = qemu
	monRes, err := loadMonitorResources(u.BaseDir)
	require.NoError(t, err)

	mSpec := u.buildMonitorSpec(rootfsParams, monRes)
	assert.Equal(t, uint(4), mSpec.ExecArgs.VCPUs)
}
