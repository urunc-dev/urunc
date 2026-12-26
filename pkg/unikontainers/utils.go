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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	securejoin "github.com/cyphar/filepath-securejoin"
	pathrs "github.com/cyphar/filepath-securejoin/pathrs-lite"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/urunc-dev/urunc/internal/constants"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

const (
	configFilename    = "config.json"
	stateFilename     = "state.json"
	monitorFilename   = "monitor.json"
	initPidFilename   = "init.pid"
	uruncJSONFilename = "urunc.json"
	rootfsDirName     = "rootfs"
)

// maxResolvConfSize bounds how much of the file mounted at /etc/resolv.conf
// is read. A resolv.conf holds a few lines, so 64 KiB leaves plenty of room.
const maxResolvConfSize = 64 << 10

const (
	virtiofsSocketTimeout      = 5 * time.Second
	virtiofsSocketPollInterval = 10 * time.Millisecond
)

// monitorResources holds the chosen guest rootfs params, the mounts and devices
// that must be replicated inside the monitor's rootfs, whether the monitor gets
// a tap device, and the block parameters the guest needs.
type monitorResources struct {
	Rootfs      types.RootfsParams     `json:"rootfs"`
	Mounts      []specs.Mount          `json:"mounts"`
	Devices     []specs.LinuxDevice    `json:"devices"`
	TUNTAP      bool                   `json:"tuntap"`
	BlockArgs   []types.BlockDevParams `json:"blockArgs"`
	Sharedfs    types.SharedfsParams   `json:"sharedfs"`
	PreStartCmd []string               `json:"preStartCmd,omitempty"`
	// StagedMounts holds the destination and the propagation options of
	// each staged mount, in order.
	StagedMounts []StagedMount `json:"stagedMounts,omitempty"`
}

// saveMonitorResources stores the monitorResources passed as an argument in a JSON
// file under the container's base
// directory, so that the reexec's Exec can read it back.
func saveMonitorResources(baseDir string, res monitorResources) error {
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}

	path := filepath.Join(baseDir, monitorFilename)

	// monitor.json is internal runtime state, written and read back only by the
	// urunc runtime. Keep it owner-only.
	return os.WriteFile(path, data, 0o600)
}

// loadMonitorResources reads the monitor resources file stored by InitialSetup.
func loadMonitorResources(baseDir string) (monitorResources, error) {
	var res monitorResources

	path := filepath.Join(baseDir, monitorFilename)
	data, err := os.ReadFile(path)
	if err != nil {
		return res, err
	}

	err = json.Unmarshal(data, &res)

	return res, err
}

// copyFile copies the content of source to a new file.
//
// Arguments:
//   - source: the content to copy.
//   - targetPath: the path of the copy. Missing parent directories are
//     created. copyFile follows symlinks, so targetPath must lie in a
//     directory that urunc controls, never in the image.
//
// Returns:
//   - an error when targetPath or a parent directory can not be created, or
//     when the copy fails.
func copyFile(source io.Reader, targetPath string) error {
	targetDir := filepath.Dir(targetPath)
	err := os.MkdirAll(targetDir, 0755)
	if err != nil {
		return err
	}

	target, err := os.Create(targetPath)
	if err != nil {
		return err
	}
	defer target.Close()

	_, err = io.Copy(target, source)
	if err != nil {
		return err
	}

	return nil
}

// moveFile moves a regular file out of the container rootfs, and removes the
// original file afterwards.
//
// Arguments:
//   - rootfs: the container rootfs.
//   - path: the file inside rootfs. The file must be a regular file. A
//     symlink resolves inside rootfs, and the file behind the symlink moves.
//   - targetPath: the path of the moved file, in a directory that urunc
//     controls. Missing parent directories are created.
//
// Returns:
//   - an error when path can not be opened or is not a regular file, when the
//     copy fails, or when the original file can not be removed.
func moveFile(rootfs string, path string, targetPath string) error {
	resolved, err := resolveInRootfs(rootfs, path)
	if err != nil {
		return err
	}
	root, err := confinedfd.OpenRoot(rootfs)
	if err != nil {
		return err
	}
	defer root.Close()

	// The copy and the removal act on the same entry of one open parent
	// directory, so no path is resolved again between the two. OpenAt takes
	// parent as its root. resolveInRootfs leaves no symlink in resolved, so
	// name is the file itself.
	parent, err := pathrs.OpenatInRoot(root, filepath.Dir(resolved))
	if err != nil {
		return err
	}
	defer parent.Close()
	name := filepath.Base(resolved)
	source, err := confinedfd.OpenAt(parent, name, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer source.Close()

	err = copyFile(source, targetPath)
	if err != nil {
		return err
	}

	err = unix.Unlinkat(int(parent.Fd()), name, 0)
	if err != nil {
		return fmt.Errorf("failed to remove %s: %w", path, err)
	}

	return nil
}

// resolveInRootfs resolves a path inside a rootfs with SecureJoin. The result
// holds no symlink when resolveInRootfs returns. The fd-based helpers then act
// on the file itself, not on a symlink to the file. A dangling symlink, such
// as /etc/resolv.conf in many images, resolves to its missing target, which
// pathrs can then create.
//
// Arguments:
//   - rootfs: the path of the rootfs.
//   - path: the path inside rootfs. Symlinks resolve inside rootfs.
//
// Returns:
//   - the resolved path inside rootfs, absolute and clean. The rootfs itself
//     is "/".
//   - an error when SecureJoin fails.
func resolveInRootfs(rootfs string, path string) (string, error) {
	resolved, err := securejoin.SecureJoin(rootfs, path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootfs, resolved)
	if err != nil {
		return "", err
	}

	return filepath.Join("/", rel), nil
}

// loadSpec returns the Spec found in the given bundle directory
func loadSpec(bundleDir string) (*specs.Spec, error) {
	var spec specs.Spec

	absBundleDir, err := filepath.Abs(bundleDir)
	if err != nil {
		return nil, fmt.Errorf("failed to find absolute path of bundle: %w", err)
	}

	configFile := filepath.Join(absBundleDir, configFilename)
	specData, err := os.ReadFile(configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read specification file: %w", err)
	}

	if err := json.Unmarshal(specData, &spec); err != nil {
		return nil, fmt.Errorf("failed to parse specification json: %w", err)
	}

	return &spec, nil
}

// writePidFile writes the content of pid to the file defined by path
func writePidFile(path string, pid int) error {
	var (
		tmpDir  = filepath.Dir(path)
		tmpName = filepath.Join(tmpDir, "."+filepath.Base(path))
	)
	f, err := os.OpenFile(tmpName, os.O_RDWR|os.O_CREATE|os.O_EXCL|os.O_SYNC, 0o666)
	if err != nil {
		return err
	}
	_, err = f.WriteString(strconv.Itoa(pid))
	f.Close()
	if err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// handleQueueProxy adds a hardcoded IP to the process's environment.
// Then, the container is identified as a non-bima container
// and is spawned using runc.
func handleQueueProxy(spec specs.Spec, configFile string) error {
	var readinessProbeEnv string
	for i, envVar := range spec.Process.Env {
		if strings.HasPrefix(envVar, "SERVING_READINESS_PROBE") {
			spec.Process.Env = remove(spec.Process.Env, i)
			re := regexp.MustCompile(`"host"\s*:\s*"[^"]+"`)
			readinessProbeEnv = re.ReplaceAllString(envVar, `"host":"`+constants.QueueProxyRedirectIP+`"`)
			break
		}
	}

	redirectIPEnv := fmt.Sprintf("REDIRECT_IP=%s", constants.QueueProxyRedirectIP)
	envs := []string{readinessProbeEnv, redirectIPEnv}
	spec.Process.Env = append(spec.Process.Env, envs...)

	// Get permissions of specification file
	fileInfo, err := os.Stat(configFile)
	if err != nil {
		return fmt.Errorf("error getting file info: %v", err)
	}
	permissions := fileInfo.Mode()

	// Write the modified struct back to the JSON file
	updatedData, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return fmt.Errorf("error marshalling JSON: %v", err)
	}

	err = os.WriteFile(configFile, updatedData, permissions)
	if err != nil {
		return fmt.Errorf("error writing to file: %v", err)
	}

	// Exec runc to handle the Queue Proxy container
	return nil
}

func remove(s []string, i int) []string {
	return append(s[:i], s[i+1:]...)
}

func checkValidNsPath(path string) error {
	// only set to join this namespace if it exists
	if _, err := os.Lstat(path); err != nil {
		return ErrNotExistingNS
	}
	// do not allow namespace path with comma as we use it to separate
	// the namespace paths
	if strings.ContainsRune(path, ',') {
		return fmt.Errorf("invalid namespace path %s", path)
	}

	return nil
}

func convertUint32ToIntSlice(valSlice []uint32, size int) []int {
	retSlice := make([]int, size)
	for i, val := range valSlice {
		retSlice[i] = int(val)
	}

	return retSlice
}

// TODO: Use it when we enable user namespaces
// func encodeIDMapping(idMap []specs.LinuxIDMapping) ([]byte, error) {
// 	data := bytes.NewBuffer(nil)
// 	for _, im := range idMap {
// 		line := fmt.Sprintf("%d %d %d\n", im.ContainerID, im.HostID, im.Size)
// 		if _, err := data.WriteString(line); err != nil {
// 			return nil, err
// 		}
// 	}
// 	return data.Bytes(), nil
// }

// spawnPreStart starts the pre-start process of the monitor, such as
// virtiofsd, and waits for the resources the monitor needs from it. For
// virtiofs that is the vhost-user socket: the monitor connects to it only
// once, so virtiofsd must have created it before the monitor starts.
func spawnPreStart(argv []string, sharedfsType string) error {
	err := spawnProcess(argv)
	if err != nil {
		return err
	}
	if sharedfsType != "virtiofs" {
		return nil
	}

	return waitForSocket(types.VirtiofsSocketPath, virtiofsSocketTimeout)
}

// waitForSocket waits until path is a Unix socket, or timeout elapses. It does
// not connect to the socket, since virtiofsd accepts only one client, the
// monitor.
func waitForSocket(path string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		info, err := os.Stat(path)
		if err == nil && info.Mode()&os.ModeSocket != 0 {
			return nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to stat %s: %w", path, err)
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("timed out waiting for %s: %w", path, err)
			}
			return fmt.Errorf("timed out waiting for %s: not a socket", path)
		}
		time.Sleep(virtiofsSocketPollInterval)
	}
}

// spawnProcess starts the process described by argv, whose first element is the
// binary. An empty argv is a no-op.
func spawnProcess(argv []string) error {
	if len(argv) == 0 {
		return nil
	}

	// argv is built by urunc, based on its config, not untrusted input
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Start()
	if err != nil {
		return hintHostLibs(fmt.Errorf("failed to start %s: %w", argv[0], err))
	}

	return nil
}

// hintHostLibs adds a hint about host_libs to an error of executing a binary
// in the monitor rootfs. urunc mounts the binary there before executing it.
// An ENOENT of execve then means that an interpreter of the binary is
// missing, e.g. the dynamic loader of a dynamically linked binary without its
// libraries in host_libs.
//
// Arguments:
//   - err: the error of the execution.
//
// Returns:
//   - err with the hint, when err is ENOENT.
//   - err as it is, otherwise.
func hintHostLibs(err error) error {
	if !errors.Is(err, unix.ENOENT) {
		return err
	}
	return fmt.Errorf("%w (an interpreter of the binary is missing, e.g. the dynamic loader of a dynamically linked binary, which needs its libraries in host_libs)", err)
}

func resolveAgainstBase(base string, path string) (string, error) {
	resolvedPath := path

	if !filepath.IsAbs(path) {
		baseAbs := base
		var err error

		if !filepath.IsAbs(base) {
			baseAbs, err = filepath.Abs(base)
			if err != nil {
				return "", fmt.Errorf("could not get absolute path of %s: %w", base, err)
			}
		}
		resolvedPath = filepath.Join(baseAbs, path)
	}

	return resolvedPath, nil
}

func fileExists(fpath string) bool {
	var fileInfo unix.Stat_t

	err := unix.Stat(fpath, &fileInfo)
	if err != nil {
		uniklog.Infof("Stat %s failed with: %v", fpath, err)
		return false
	}

	return true
}

// containsNS checks if the container's configuration contains a specific namespace
func findNS(namespaces []specs.LinuxNamespace, nsType specs.LinuxNamespaceType) (string, error) {
	for _, ns := range namespaces {
		if ns.Type == nsType {
			err := checkValidNsPath(ns.Path)
			if err != nil {
				return "", err
			}
			return ns.Path, nil
		}
	}

	return "", fmt.Errorf("namespace %s was not found", string(nsType))
}

func executeHook(hook specs.Hook, state []byte) error {
	var stdout, stderr bytes.Buffer
	var cancel context.CancelFunc
	ctx := context.Background()

	// Apply hook-specific timeout if set, otherwise use global config timeout
	if hook.Timeout != nil && *hook.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(*hook.Timeout)*time.Second)
	}
	if cancel != nil {
		defer cancel()
	}

	// Skip the first argument (the binary name) because CommandContext() adds
	// the binary path as the first arg automatically.
	args := hook.Args
	if len(args) > 0 {
		args = args[1:]
	}
	// Hook path and args come from OCI runtime spec configuration.
	// We are expected to execute whatever is there.
	cmd := exec.CommandContext(ctx, hook.Path, args...) // nolint:gosec
	cmd.Env = hook.Env
	cmd.Stdin = bytes.NewReader(state)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("failed hook: %s stdout: %s stderr %s error: %w", hook.Path, stdout.String(), stderr.String(), err)
	}

	return nil
}

// resolvConfMount returns the mount of the container's /etc/resolv.conf,
// or false when there is none. Mounts apply in order, so the last one is the
// file the container sees.
func resolvConfMount(mounts []specs.Mount) (specs.Mount, bool) {
	for i := len(mounts) - 1; i >= 0; i-- {
		if filepath.Clean(mounts[i].Destination) == "/etc/resolv.conf" {
			return mounts[i], true
		}
	}
	return specs.Mount{}, false
}

// readHostFile reads the start of a regular file of the host, such as the
// source of a bind mount.
//
// Arguments:
//   - path: the file on the host. Symlinks resolve as in os.Open.
//   - limit: the most bytes to read. A larger file is cut at limit.
//
// Returns:
//   - at most limit bytes from the start of the file.
//   - an error when path can not be opened or read, or when path is not a
//     regular file. In the last case the error wraps confinedfd.ErrNotRegular.
func readHostFile(path string, limit int64) ([]byte, error) {
	// The type check comes before the open, since opening a FIFO blocks and
	// opening a device node runs its driver.
	f, _, err := confinedfd.OpenHostWithStat(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return io.ReadAll(io.LimitReader(f, limit))
}

func getDNSServer(mounts []specs.Mount) string {
	m, ok := resolvConfMount(mounts)
	if !ok {
		return ""
	}
	resolvConf := m.Source

	data, err := readHostFile(resolvConf, maxResolvConfSize)
	if err != nil {
		uniklog.Warnf("Failed to read %s: %v", resolvConf, err)
		return ""
	}

	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		addr := net.ParseIP(fields[1])
		if addr != nil && addr.To4() != nil && !addr.IsLoopback() {
			return addr.String()
		}
	}

	uniklog.Warnf("no usable IPv4 nameserver found in %s; the guest will use the default DNS server", resolvConf)
	return ""
}
