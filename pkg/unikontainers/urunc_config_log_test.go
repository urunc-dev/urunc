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
	"bytes"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestParseLogMetricsConfigMissingFileDoesNotLog(t *testing.T) {
	var buf bytes.Buffer
	logger := logrus.StandardLogger()
	previous := logger.Out
	logger.SetOutput(&buf)
	t.Cleanup(func() { logger.SetOutput(previous) })

	_, err := ParseLogMetricsConfig(filepath.Join(t.TempDir(), "missing.toml"))
	if err == nil {
		t.Fatal("missing config returned no error")
	}
	if buf.Len() != 0 {
		t.Fatalf("missing config wrote a log before the CLI formatter was set: %s", buf.String())
	}
}
