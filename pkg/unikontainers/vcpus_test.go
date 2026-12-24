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
	"cmp"
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/hypervisors"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
	"github.com/urunc-dev/urunc/pkg/unikontainers/unikernels"
	"golang.org/x/sys/unix"
)

// TestSandboxVCPUs checks the vCPU count of each policy and every cap on it.
func TestSandboxVCPUs(t *testing.T) {
	t.Parallel()

	const def = 3 // default_vcpus, different from every count below
	tests := []struct {
		name       string
		policy     string
		maxVCPUs   uint
		resources  *specs.LinuxResources
		monitorMax uint // 0 means 255
		guestMax   uint // 0 means 1024
		want       uint
	}{
		{name: "fixed ignores the limit", policy: vcpuSizingFixed,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(800000))}), want: def},
		{name: "fixed is capped by the cpuset", policy: vcpuSizingFixed,
			resources: cpuResources(specs.LinuxCPU{Cpus: "4-5"}), want: 2},
		{name: "limit rounded up", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(150000)), Period: new(uint64(100000))}), want: 2},
		{name: "limit rounded down", policy: vcpuSizingCgroupsDown,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(150000)), Period: new(uint64(100000))}), want: 1},
		{name: "whole limit", policy: vcpuSizingCgroupsDown,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(50000)), Period: new(uint64(25000))}), want: 2},
		{name: "limit without a period", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(450000))}), want: 5},
		{name: "limit with a zero period", policy: vcpuSizingCgroupsDown,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(450000)), Period: new(uint64(0))}), want: 4},
		{name: "limit below one CPU rounded up", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(1000))}), want: 1},
		{name: "limit below one CPU rounded down", policy: vcpuSizingCgroupsDown,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(1000))}), want: 1},
		{name: "limit wins over the shares", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(200000)), Shares: new(uint64(4096))}), want: 2},
		{name: "exclusive CPUs", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(-1)), Cpus: "2-5", Shares: new(uint64(1024))}), want: 4},
		{name: "no limit and no cpuset uses the shares", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(-1)), Shares: new(uint64(5120))}), want: 5},
		{name: "zero quota uses the shares", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(0)), Shares: new(uint64(5120))}), want: 5},
		{name: "shares of a BestEffort pod", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Shares: new(uint64(2))}), want: 1},
		{name: "shares of one CPU", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Shares: new(uint64(1024))}), want: 1},
		{name: "shares rounded up with cgroups_down", policy: vcpuSizingCgroupsDown,
			resources: cpuResources(specs.LinuxCPU{Shares: new(uint64(1536))}), want: 2},
		{name: "no limit and no shares", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{}), want: def},
		{name: "no CPU resources", policy: vcpuSizingCgroupsUp,
			resources: &specs.LinuxResources{}, want: def},
		{name: "no resources", policy: vcpuSizingCgroupsDown, want: def},
		{name: "cpuset caps the limit", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(400000)), Cpus: "0,2"}), want: 2},
		{name: "max_vcpus caps the limit", policy: vcpuSizingCgroupsUp, maxVCPUs: 2,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(400000))}), want: 2},
		{name: "monitor maximum caps the limit", policy: vcpuSizingCgroupsUp, monitorMax: 32,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(6400000))}), want: 32},
		{name: "guest maximum caps the limit", policy: vcpuSizingCgroupsUp, guestMax: 1,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(400000))}), want: 1},
		{name: "guest maximum caps default_vcpus", policy: vcpuSizingFixed, guestMax: 1, want: 1},
		{name: "largest limit", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Quota: new(int64(math.MaxInt64)), Period: new(uint64(1))}), want: 255},
		{name: "largest shares", policy: vcpuSizingCgroupsUp,
			resources: cpuResources(specs.LinuxCPU{Shares: new(uint64(math.MaxUint64))}), want: 255},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			monCfg := types.MonitorConfig{DefaultVCPUs: def, MaxVCPUs: tt.maxVCPUs, VCPUSizingPolicy: tt.policy}
			monitorMax := cmp.Or(tt.monitorMax, 255)
			guestMax := cmp.Or(tt.guestMax, 1024)
			vcpus, err := sandboxVCPUs(monCfg, tt.resources, monitorMax, guestMax)
			require.NoError(t, err)
			assert.Equal(t, tt.want, vcpus)
		})
	}
}

// TestSandboxVCPUsCpuset checks that a hostile cpuset fails create, and that the
// largest and the longest valid ones do not.
func TestSandboxVCPUsCpuset(t *testing.T) {
	t.Parallel()

	monCfg := types.MonitorConfig{DefaultVCPUs: 1, VCPUSizingPolicy: vcpuSizingCgroupsUp}
	for _, cpus := range []string{"3-1", "65536", "0-65536", "a", "0-3:1/2", "N", "-1", ",", "0,,a", "4294967296"} {
		_, err := sandboxVCPUs(monCfg, cpuResources(specs.LinuxCPU{Cpus: cpus}), 255, 1024)
		assert.ErrorContains(t, err, "invalid cpuset", cpus)
	}

	vcpus, err := sandboxVCPUs(monCfg, cpuResources(specs.LinuxCPU{Quota: new(int64(-1)), Cpus: "0-65535"}), 255, 1024)
	require.NoError(t, err)
	assert.Equal(t, uint(255), vcpus)

	longest := strings.Repeat("0,", maxCpusetLen/2-1) + "10"
	vcpus, err = sandboxVCPUs(monCfg, cpuResources(specs.LinuxCPU{Quota: new(int64(-1)), Cpus: longest}), 255, 1024)
	require.NoError(t, err)
	assert.Equal(t, uint(2), vcpus)

	_, err = sandboxVCPUs(monCfg, cpuResources(specs.LinuxCPU{Cpus: longest + "0"}), 255, 1024)
	assert.ErrorContains(t, err, "invalid cpuset: 4097 bytes is above the maximum of 4096")
}

// cpuResources returns container resources that hold only cpu.
func cpuResources(cpu specs.LinuxCPU) *specs.LinuxResources {
	return &specs.LinuxResources{CPU: &cpu}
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

// TestCapVCPUsToAffinity checks the cap against the affinity of the test, and
// against an affinity of a single CPU.
func TestCapVCPUsToAffinity(t *testing.T) {
	t.Parallel()
	runtime.LockOSThread() // the affinity belongs to the thread

	set := unix.NewCPUSet(maxKernelCPUs)
	require.NoError(t, unix.SchedGetaffinityDynamic(0, set))
	cpus := uint(set.Count())
	check := func(vcpus uint, want uint) {
		t.Helper()
		got, err := capVCPUsToAffinity(vcpus)
		require.NoError(t, err)
		assert.Equal(t, want, got, "count for %d vCPUs", vcpus)
	}

	check(cpus, cpus)
	check(cpus+1, cpus)
	check(0, 1)
	pinToOneCPU(t)
	check(8, 1)
	check(1, 1)
}

// TestBuildMonitorCmdVCPUs checks that the affinity cap reaches the command
// line of the monitor.
func TestBuildMonitorCmdVCPUs(t *testing.T) {
	t.Parallel()
	pinToOneCPU(t)

	monitors := map[string]types.MonitorConfig{"qemu": {BinaryPath: "/usr/local/bin/monitor"}}
	vmm, err := hypervisors.NewVMM(hypervisors.QemuVmm, monitors)
	require.NoError(t, err)
	unikernel, err := unikernels.New("linux")
	require.NoError(t, err)

	cmd, err := buildMonitorCmd(vmm, types.ExecArgs{VCPUs: 8}, unikernel)
	require.NoError(t, err)
	assert.Contains(t, strings.Join(cmd, " "), "-smp 1 ")
}

// pinToOneCPU limits the thread of the test to the first CPU that the thread
// may run on. The thread stays locked, so Go drops the thread when the test
// ends and no other test gets the changed affinity.
func pinToOneCPU(t *testing.T) {
	t.Helper()
	runtime.LockOSThread()

	set := unix.NewCPUSet(maxKernelCPUs)
	require.NoError(t, unix.SchedGetaffinityDynamic(0, set))
	first := 0
	for !set.IsSet(first) {
		first++
	}
	set.Zero()
	set.Set(first)
	require.NoError(t, unix.SchedSetaffinityDynamic(0, set))
}
