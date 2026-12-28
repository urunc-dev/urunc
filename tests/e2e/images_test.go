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

package urunce2etesting

import (
	"testing"

	"github.com/onsi/ginkgo/v2/types"
)

func TestSelectedImages(t *testing.T) {
	cases := []containerTestArgs{
		{Name: "A", Image: "hello"},
		{Name: "B", Image: "hello"},
		{Name: "C", Image: "redis"},
	}

	selected := map[caseKey]bool{
		{"Nerdctl", "A"}: true,
		{"Nerdctl", "B"}: true,
		{"Docker", "C"}:  true,
	}

	got := selectedImages("Nerdctl", cases, selected)

	if len(got) != 1 || got[0] != "hello" {
		t.Fatalf("expected only hello, got %v", got)
	}

	if got := selectedImages("Ctr", cases, selected); len(got) != 0 {
		t.Fatalf("unexpected images %v", got)
	}
}

func TestPreviewCases(t *testing.T) {
	report := types.Report{SpecReports: types.SpecReports{
		{
			State:                   types.SpecStatePassed,
			ContainerHierarchyTexts: []string{"Docker", "detached"},
			LeafNodeText:            "redis",
		},
		{
			State:                   types.SpecStateSkipped,
			ContainerHierarchyTexts: []string{"Nerdctl", "detached"},
			LeafNodeText:            "redis",
		},
		{
			State:        types.SpecStatePassed,
			LeafNodeText: "setup",
		},
	}}

	got := previewCases(report)
	if len(got) != 1 || !got[caseKey{"Docker", "redis"}] {
		t.Fatalf("expected only Docker redis, got %v", got)
	}
}
