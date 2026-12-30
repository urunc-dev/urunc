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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"testing"

	containersapi "github.com/containerd/containerd/api/services/containers/v1"
	contentapi "github.com/containerd/containerd/api/services/content/v1"
	imagesapi "github.com/containerd/containerd/api/services/images/v1"
	typesapi "github.com/containerd/containerd/api/types"
	"github.com/containerd/containerd/v2/core/images"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	imagespec "github.com/opencontainers/image-spec/specs-go/v1"
	runtimespec "github.com/opencontainers/runtime-spec/specs-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	testNamespace = "k8s.io"
	testDigest    = "sha256:x"
	testImage     = "registry.example/image:tag"
	labelKey      = uruncPrefix + "a"
)

// fakeStore is a content store that holds one blob and sends it in chunks.
type fakeStore struct {
	contentapi.ContentClient
	grpc.ClientStream
	chunks       [][]byte
	size         int64
	readFails    bool
	streamBreaks bool // fail before the last chunk
	reads        int
	wrongRead    bool // a Read asked for another digest, size or namespace
}

func (s *fakeStore) Read(ctx context.Context, req *contentapi.ReadContentRequest, _ ...grpc.CallOption) (contentapi.Content_ReadClient, error) {
	s.reads++
	if ns, _ := namespaces.Namespace(ctx); ns != testNamespace || req.Digest != testDigest || req.Size != s.size {
		s.wrongRead = true
	}
	if s.readFails {
		return nil, errors.New("read failed")
	}
	return s, nil
}

func (s *fakeStore) Recv() (*contentapi.ReadContentResponse, error) {
	if len(s.chunks) == 0 {
		return nil, io.EOF
	}
	if s.streamBreaks && len(s.chunks) == 1 {
		return nil, errors.New("stream broke")
	}
	data := s.chunks[0]
	s.chunks = s.chunks[1:]
	return &contentapi.ReadContentResponse{Data: data}, nil
}

// fetch runs fetchUruncAnnotations with a urunc label, a label that only looks
// like one, and a manifest in a fake store.
func fetch(mediaType string, manifest []byte, store *fakeStore) (map[string]string, error) {
	store.size = int64(len(manifest))
	fetcher := &annotationFetcher{
		containerLabels: map[string]string{labelKey: "label", "com.urunc.unikernel-c": "3"},
		contentClient:   store,
		namespace:       testNamespace,
	}
	if mediaType != "" {
		fetcher.target = &typesapi.Descriptor{MediaType: mediaType, Digest: testDigest, Size: store.size}
	}
	return fetcher.fetchUruncAnnotations(context.Background())
}

func TestFetchUruncAnnotations(t *testing.T) {
	manifest := `{"annotations":{"` + labelKey + `":"manifest","` + uruncPrefix + `b":"2","com.urunc.c":"3"}}`
	tests := []struct {
		name      string
		mediaType string
		store     fakeStore
		want      map[string]string
		wantErr   bool
		wantReads int
	}{
		{name: "manifest overrides the label, in two chunks", mediaType: imagespec.MediaTypeImageManifest,
			store:     fakeStore{chunks: [][]byte{[]byte(manifest[:7]), []byte(manifest[7:])}},
			want:      map[string]string{labelKey: "manifest", uruncPrefix + "b": "2"},
			wantReads: 1},
		{name: "docker manifest", mediaType: images.MediaTypeDockerSchema2Manifest,
			store:     fakeStore{chunks: [][]byte{[]byte(manifest)}},
			want:      map[string]string{labelKey: "manifest", uruncPrefix + "b": "2"},
			wantReads: 1},
		{name: "index is not read", mediaType: imagespec.MediaTypeImageIndex,
			store: fakeStore{chunks: [][]byte{[]byte(manifest)}},
			want:  map[string]string{labelKey: "label"}},
		{name: "no image is not read",
			want: map[string]string{labelKey: "label"}},
		{name: "read fails", mediaType: imagespec.MediaTypeImageManifest,
			store:   fakeStore{chunks: [][]byte{[]byte("{}")}, readFails: true},
			wantErr: true, wantReads: 1},
		{name: "stream breaks", mediaType: imagespec.MediaTypeImageManifest,
			store:   fakeStore{chunks: [][]byte{[]byte("{}"), []byte("")}, streamBreaks: true},
			wantErr: true, wantReads: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var blob []byte
			for _, c := range tt.store.chunks {
				blob = append(blob, c...)
			}
			got, err := fetch(tt.mediaType, blob, &tt.store)
			if (err != nil) != tt.wantErr || (err != nil && got != nil) {
				t.Fatalf("got %v, error %v, want an error: %v", got, err, tt.wantErr)
			}
			if tt.store.reads != tt.wantReads || tt.store.wrongRead {
				t.Fatalf("store read %d times, want %d, wrong request: %v", tt.store.reads, tt.wantReads, tt.store.wrongRead)
			}
			if !tt.wantErr && !maps.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// fakeImages answers the image lookups of a session.
type fakeImages struct {
	target    *typesapi.Descriptor // nil makes the lookup fail
	reads     int
	wrongRead bool // a lookup asked for another image or namespace
}

// intercept answers a call in place of containerd.
func (i *fakeImages) intercept(ctx context.Context, method string, req, reply any, _ *grpc.ClientConn, _ grpc.UnaryInvoker, _ ...grpc.CallOption) error {
	get, isGet := req.(*imagesapi.GetImageRequest)
	resp, isGetReply := reply.(*imagesapi.GetImageResponse)
	if !isGet || !isGetReply {
		return errors.New("unexpected call to " + method)
	}
	i.reads++
	if ns, _ := namespaces.Namespace(ctx); ns != testNamespace || get.Name != testImage {
		i.wrongRead = true
	}
	if i.target == nil {
		return errors.New("lookup failed")
	}
	resp.Image = &imagesapi.Image{Name: get.Name, Target: i.target}
	return nil
}

// newTestSession returns a session for container. Its connection never dials,
// because fake answers the calls.
func newTestSession(t *testing.T, container *containersapi.Container, fake *fakeImages) *Session {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///unused",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(fake.intercept))
	if err != nil {
		t.Fatal(err)
	}
	session := &Session{conn: conn, namespace: testNamespace, containerID: testContainerID, container: container}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestNewAnnotationFetcher(t *testing.T) {
	target := &typesapi.Descriptor{MediaType: imagespec.MediaTypeImageManifest, Digest: testDigest, Size: 2}
	tests := []struct {
		name       string
		image      string
		images     fakeImages
		wantTarget bool
		wantReads  int
	}{
		{name: "image found", image: testImage, images: fakeImages{target: target}, wantTarget: true, wantReads: 1},
		{name: "image lookup fails", image: testImage, wantReads: 1},
		{name: "no image is not looked up", images: fakeImages{target: target}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			labels := map[string]string{labelKey: "label"}
			session := newTestSession(t, &containersapi.Container{Image: tt.image, Labels: labels}, &tt.images)

			fetcher, err := newAnnotationFetcher(context.Background(), session)
			if err != nil {
				t.Fatal(err)
			}
			if tt.images.reads != tt.wantReads || tt.images.wrongRead {
				t.Fatalf("image looked up %d times, want %d, wrong request: %v", tt.images.reads, tt.wantReads, tt.images.wrongRead)
			}
			if !maps.Equal(fetcher.containerLabels, labels) || fetcher.namespace != testNamespace {
				t.Fatalf("got labels %v, namespace %q", fetcher.containerLabels, fetcher.namespace)
			}
			if !tt.wantTarget {
				if fetcher.target != nil {
					t.Fatalf("got target %v, want none", fetcher.target)
				}
				return
			}
			if fetcher.target.GetDigest() != testDigest || fetcher.target.GetMediaType() != target.MediaType || fetcher.target.GetSize() != target.Size {
				t.Fatalf("got target %v, want %v", fetcher.target, target)
			}
		})
	}
}

func TestInjectUruncAnnotations(t *testing.T) {
	const config = `{"annotations":{"` + labelKey + `":"spec"}}`
	uruncLabels := &containersapi.Container{Labels: map[string]string{labelKey: "label", uruncPrefix + "b": "2", "other": "3"}}
	tests := []struct {
		name      string
		container *containersapi.Container
		noConfig  bool
		want      map[string]string // nil means that config.json stays as it is
		wantErr   bool
	}{
		{name: "missing annotations are added", container: uruncLabels,
			want: map[string]string{labelKey: "spec", uruncPrefix + "b": "2"}},
		{name: "no urunc annotations",
			container: &containersapi.Container{Labels: map[string]string{"other": "3"}}},
		{name: "container is not loaded", wantErr: true},
		{name: "no config.json", container: uruncLabels, noConfig: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bundle := t.TempDir()
			path := filepath.Join(bundle, "config.json")
			if !tt.noConfig {
				if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			err := InjectUruncAnnotations(context.Background(), newTestSession(t, tt.container, &fakeImages{}), bundle)
			if (err != nil) != tt.wantErr {
				t.Fatalf("got error %v, want an error: %v", err, tt.wantErr)
			}
			if tt.noConfig {
				return
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == nil {
				if !bytes.Equal(got, []byte(config)) {
					t.Fatalf("config.json changed to %s", got)
				}
				return
			}
			var spec runtimespec.Spec
			if err := json.Unmarshal(got, &spec); err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(spec.Annotations, tt.want) {
				t.Fatalf("got %v, want %v", spec.Annotations, tt.want)
			}
		})
	}
}
