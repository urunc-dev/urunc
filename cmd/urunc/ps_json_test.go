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

import "testing"

func TestPSWritesJSON(t *testing.T) {
	t.Parallel()
	tests := []struct {
		args []string
		want bool
	}{
		{[]string{"urunc", "ps", "--format", "json", "abc"}, true},
		{[]string{"urunc", "ps", "--format=json", "abc"}, true},
		{[]string{"urunc", "ps", "-f", "json", "abc"}, true},
		{[]string{"urunc", "--debug", "ps", "--format", "json", "abc"}, true},
		{[]string{"urunc", "ps", "--format", "table", "abc"}, false},
		{[]string{"urunc", "ps", "abc"}, false},
		{[]string{"urunc", "create", "--format", "json"}, false},
	}
	for _, tt := range tests {
		if got := psWritesJSON(tt.args); got != tt.want {
			t.Errorf("psWritesJSON(%q) = %v, want %v", tt.args, got, tt.want)
		}
	}
}
