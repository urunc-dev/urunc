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

package containerd

import (
	"context"
	"errors"
	"strings"
	"testing"

	containersapi "github.com/containerd/containerd/api/services/containers/v1"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"google.golang.org/grpc"
)

const testContainerID = "container-1"

// fakeContainers is a containers client that gives the same answer to every Get.
type fakeContainers struct {
	containersapi.ContainersClient
	resp      *containersapi.GetContainerResponse
	err       error
	wrongRead bool // a Get asked for another container or namespace
}

func (c *fakeContainers) Get(ctx context.Context, req *containersapi.GetContainerRequest, _ ...grpc.CallOption) (*containersapi.GetContainerResponse, error) {
	if ns, _ := namespaces.Namespace(ctx); ns != testNamespace || req.ID != testContainerID {
		c.wrongRead = true
	}
	return c.resp, c.err
}

func TestLoadContainer(t *testing.T) {
	container := &containersapi.Container{ID: testContainerID}
	tests := []struct {
		name    string
		client  fakeContainers
		wantErr string
	}{
		{name: "found",
			client: fakeContainers{resp: &containersapi.GetContainerResponse{Container: container}}},
		{name: "get fails",
			client:  fakeContainers{err: errors.New("get failed")},
			wantErr: "get failed"},
		{name: "response without a container",
			client:  fakeContainers{resp: &containersapi.GetContainerResponse{}},
			wantErr: "response missing container"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := loadContainer(context.Background(), testNamespace, testContainerID, &tt.client)
			if tt.client.wrongRead {
				t.Fatal("asked for another container or namespace")
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || got != nil {
					t.Fatalf("got %v, error %v, want the error %q", got, err, tt.wantErr)
				}
				return
			}
			if err != nil || got != container {
				t.Fatalf("got %v, error %v, want %v", got, err, container)
			}
		})
	}
}

// TestOpenSessionInvalidArguments covers the checks before the dial. The
// context is canceled, so that a missing check fails without waiting for it.
func TestOpenSessionInvalidArguments(t *testing.T) {
	tests := []struct {
		name        string
		address     string
		containerID string
		namespace   string
		wantErr     string
	}{
		{name: "no address", containerID: testContainerID, namespace: testNamespace,
			wantErr: "containerd address is empty"},
		{name: "no container id", address: "unused.sock", namespace: testNamespace,
			wantErr: "container id is empty"},
		{name: "no namespace", address: "unused.sock", containerID: testContainerID,
			wantErr: "namespace is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if tt.namespace != "" {
				ctx = namespaces.WithNamespace(ctx, tt.namespace)
			}
			session, err := OpenSession(ctx, tt.address, tt.containerID)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) || session != nil {
				t.Fatalf("got session %v, error %v, want the error %q", session, err, tt.wantErr)
			}
		})
	}
}
