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
	"fmt"

	"github.com/opencontainers/runc/libcontainer/configs"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/sirupsen/logrus"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

// defaultCPUPeriod is the CFS period, in microseconds, of a CPU quota without
// a period. runc and the kernel use the same default.
const defaultCPUPeriod uint64 = 100000

// maxCpusetLen is the length in bytes of the longest cpuset that urunc parses.
// The parser bounds the CPU numbers but not the count of ranges, so repeated
// ranges such as 0-65535 would keep create busy for seconds.
const maxCpusetLen = 4096

// sharesPerCPU is the cpu.shares value of one requested CPU. Kubernetes gives
// every requested CPU 1024 shares.
const sharesPerCPU uint64 = 1024

// sandboxVCPUs returns the vCPU count of the sandbox. The vcpu_sizing_policy of
// the monitor derives the count from the CPU resources of the container or
// takes default_vcpus. The count never exceeds the CPUs of the cpuset of the
// container, max_vcpus, or the maximums of the monitor and the guest. A count
// above one of them is not an error: the sandbox gets the lowest of them.
//
// Arguments:
//   - monCfg: the configuration of the monitor. vcpu_sizing_policy selects the
//     source of the count, default_vcpus is the fallback and max_vcpus a cap.
//   - resources: the resources of the container in the OCI spec, nil if unset.
//   - monitorMax: the MaxVCPUs result of the monitor.
//   - guestMax: the MaxVCPUs result of the guest.
//
// Returns:
//   - the vCPU count, at least 1.
//   - an error when the cpuset of the container is too long or is not a valid
//     CPU list.
func sandboxVCPUs(monCfg types.MonitorConfig, resources *specs.LinuxResources, monitorMax uint, guestMax uint) (uint, error) {
	var cpu *specs.LinuxCPU
	if resources != nil {
		cpu = resources.CPU
	}
	cpusetCPUs, err := cpusetSize(cpu)
	if err != nil {
		return 0, err
	}

	limit := min(monitorMax, guestMax)
	if cpusetCPUs > 0 {
		limit = min(limit, cpusetCPUs)
	}
	if monCfg.MaxVCPUs > 0 {
		limit = min(limit, monCfg.MaxVCPUs)
	}
	count := policyVCPUs(monCfg, cpu, cpusetCPUs)
	// The count is at most limit, so it fits in a uint.
	vcpus := max(uint(min(count, uint64(limit))), 1)

	log := uniklog.WithFields(logrus.Fields{
		"policy":       monCfg.VCPUSizingPolicy,
		"policy vcpus": count,
		"cpuset cpus":  cpusetCPUs,
		"max_vcpus":    monCfg.MaxVCPUs,
		"monitor max":  monitorMax,
		"guest max":    guestMax,
	})
	log.Debugf("sandbox vCPUs: %d", vcpus)
	if monCfg.VCPUSizingPolicy == vcpuSizingFixed && vcpus < monCfg.DefaultVCPUs {
		log.Warnf("default_vcpus lowered from %d to %d", monCfg.DefaultVCPUs, vcpus)
	}

	return vcpus, nil
}

// policyVCPUs returns the vCPU count that the vcpu_sizing_policy of the monitor
// asks for, before any cap. The fixed policy always gives default_vcpus. The
// cgroups policies use the first of the following that the container sets:
//  1. A positive quota: the quota divided by the period, rounded up or down as
//     the policy says. A quota of 0 means no limit, as CRI-O sets it.
//  2. A negative quota with a cpuset: the number of CPUs in the cpuset. Such a
//     container has these CPUs for itself.
//  3. The shares: the shares divided by 1024, always rounded up, because they
//     hold the CPU request, which is a minimum. Kubernetes sets 2 shares when
//     there is no request, which gives 1 vCPU.
//  4. None of them: default_vcpus.
//
// Arguments:
//   - monCfg: the configuration of the monitor, with its vcpu_sizing_policy
//     and default_vcpus.
//   - cpu: the CPU resources of the container, nil if unset.
//   - cpusetCPUs: the CPU count of the cpuset of the container, 0 if unset.
//
// Returns:
//   - the vCPU count. It is 0 when cgroups_down rounds down a quota below one
//     period, and it can be above every maximum.
func policyVCPUs(monCfg types.MonitorConfig, cpu *specs.LinuxCPU, cpusetCPUs uint) uint64 {
	if monCfg.VCPUSizingPolicy == vcpuSizingFixed || cpu == nil {
		return uint64(monCfg.DefaultVCPUs)
	}
	if cpu.Quota != nil && *cpu.Quota > 0 {
		period := defaultCPUPeriod
		if cpu.Period != nil && *cpu.Period > 0 {
			period = *cpu.Period
		}
		roundUp := monCfg.VCPUSizingPolicy == vcpuSizingCgroupsUp
		return divideCPUs(uint64(*cpu.Quota), period, roundUp)
	}
	if cpu.Quota != nil && *cpu.Quota < 0 && cpusetCPUs > 0 {
		return uint64(cpusetCPUs)
	}
	if cpu.Shares != nil && *cpu.Shares > 0 {
		return divideCPUs(*cpu.Shares, sharesPerCPU, true)
	}
	return uint64(monCfg.DefaultVCPUs)
}

// divideCPUs converts an amount of CPU time or shares into a number of CPUs.
//
// Arguments:
//   - amount: the CPU time or the shares.
//   - perCPU: the amount of one CPU, above 0.
//   - roundUp: whether a remainder adds one CPU. Otherwise it is dropped.
//
// Returns:
//   - amount divided by perCPU, rounded as roundUp says.
func divideCPUs(amount uint64, perCPU uint64, roundUp bool) uint64 {
	cpus := amount / perCPU
	if roundUp && amount%perCPU != 0 {
		cpus++
	}
	return cpus
}

// cpusetSize returns the number of CPUs in the cpuset of the container.
//
// Arguments:
//   - cpu: the CPU resources of the container, nil if unset.
//
// Returns:
//   - the number of CPUs in cpu.Cpus, 0 when it is unset or empty.
//   - an error when cpu.Cpus is longer than maxCpusetLen, is not a valid CPU
//     list, or lists a CPU above the highest one that runc accepts.
func cpusetSize(cpu *specs.LinuxCPU) (uint, error) {
	if cpu == nil || cpu.Cpus == "" {
		return 0, nil
	}
	if len(cpu.Cpus) > maxCpusetLen {
		return 0, fmt.Errorf("invalid cpuset: %d bytes is above the maximum of %d", len(cpu.Cpus), maxCpusetLen)
	}
	set, err := configs.ToCPUSet(cpu.Cpus)
	if err != nil {
		return 0, fmt.Errorf("invalid cpuset %q: %w", cpu.Cpus, err)
	}
	// Count is never negative.
	return uint(set.Count()), nil
}
