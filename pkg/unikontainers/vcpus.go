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

import "github.com/sirupsen/logrus"

// capVCPUs lowers a vCPU count to the highest count that both the monitor and
// the guest accept. A count above a maximum is not an error: the guest gets the
// maximum, and a debug message records the change.
//
// Arguments:
//   - n: the vCPU count to cap. 0 counts as 1.
//   - monitorMax: the MaxVCPUs result of the monitor.
//   - guestMax: the MaxVCPUs result of the guest.
//
// Returns:
//   - the count: at least 1, and at most the lower of the two maximums when
//     that maximum is at least 1.
func capVCPUs(n uint, monitorMax uint, guestMax uint) uint {
	capped := max(min(n, monitorMax, guestMax), 1)
	if capped != n {
		uniklog.WithFields(logrus.Fields{
			"vcpus":       n,
			"monitor max": monitorMax,
			"guest max":   guestMax,
		}).Debugf("vCPU count set to %d", capped)
	}

	return capped
}
