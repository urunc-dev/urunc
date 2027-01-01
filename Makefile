# Copyright (c) 2023-2026, Nubificus LTD
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Versioning variables
COMMIT         := $(shell git describe --dirty --long --always)
VERSION        := $(shell cat $(CURDIR)/VERSION)-$(COMMIT)

# Path variables
#
# Use absolute paths just for sanity.
#? BUILD_DIR Directory to place produced binaries (default: ${CWD}/dist)
BUILD_DIR      ?= ${CURDIR}/dist
VENDOR_DIR     := ${CURDIR}/vendor
#? PREFIX Directory to install urunc and shim (default: /usr/local/bin)
PREFIX         ?= /usr/local/bin

# Architecture specific variables
#
# Do not allow building of unsupported or untested host architectures
#? ARCH Target architecture (default: Host arch)
ifeq ($(origin ARCH), undefined)
    UNAME_ARCH := $(shell uname -m)
    ifeq ($(UNAME_ARCH),x86_64)
        ARCH := amd64
    else ifeq ($(UNAME_ARCH),aarch64)
        ARCH := arm64
    else
        $(error Unsupported architecture: $(UNAME_ARCH))
    endif
endif

# Binary variables
URUNC_BIN      := $(BUILD_DIR)/urunc
SHIM_BIN       := $(BUILD_DIR)/containerd-shim-urunc-v2

# Golang variables
#? GO go binary to use (default: go)
GO             ?= go
GO_FLAGS       := GOOS=linux
CGO            := CGO_ENABLED=1
NOCGO          := CGO_ENABLED=0
TEST_FLAGS     := "-count=1"
TEST_OPTS      += -timeout 20m
#? URUNC_E2E_TEST_KEEP_IMAGES Set to 1 to keep images pulled by end-to-end tests (default: 0)
URUNC_E2E_TEST_KEEP_IMAGES ?= 0
# Skip the execution of a test
#   make test_crictl SKIP="Firecracker-unikraft-httpreply-static-net"
#   make test_crictl SKIP="Crictl.*(CaseA|CaseB)"
GINKGO_SKIP    := $(if $(SKIP),--ginkgo.skip="$(SKIP)")
#? FUZZTIME How long each fuzz target runs (default: 15s)
FUZZTIME       ?= 15s
BUILD_TAGS     ?= netgo osusergo

# Linking variables
LDFLAGS_COMMON   := -X main.version=$(VERSION)
LDFLAGS_EXTERNAL := -linkmode external
LDFLAGS_STATIC   := -extldflags -static
LDFLAGS_OPT      := -s -w

# Source files variables
#
# Add all urunc specific go packages as dependency for building
# or the shimAny change ina go file will result to rebuilding urunc
URUNC_SRC      := $(wildcard $(CURDIR)/cmd/urunc/*.go)
URUNC_SRC      += $(wildcard $(CURDIR)/pkg/unikontainers/*.go)
URUNC_SRC      += $(wildcard $(CURDIR)/pkg/unikontainers/hypervisors/*.go)
URUNC_SRC      += $(wildcard $(CURDIR)/pkg/unikontainers/unikernels/*.go)
URUNC_SRC      += $(wildcard $(CURDIR)/pkg/unikontainers/types/*.go)
URUNC_SRC      += $(wildcard $(CURDIR)/pkg/unikontainers/initrd/*.go)
URUNC_SRC      += $(wildcard $(CURDIR)/pkg/unikontainers/internal/confinedfd/*.go)
URUNC_SRC      += $(wildcard $(CURDIR)/pkg/network/*.go)
SHIM_SRC       := $(wildcard $(CURDIR)/cmd/containerd-shim-urunc-v2/*.go)
SHIM_SRC       += $(wildcard $(CURDIR)/pkg/containerd-shim/*.go)
SHIM_SRC       += $(wildcard $(CURDIR)/pkg/containerd-shim/containerd/*.go)

#? CNTR_TOOL Tool to run the linter container (default: docker)
CNTR_TOOL ?= docker
CNTR_OPTS ?= run --rm -it

# Linking variables
LINT_CNTR_OPTS ?= $(CNTR_OPTS) -v $(CURDIR):/app -w /app
#? LINT_CNTR_IMG The linter image to use (default: golangci/golangci-lint:v2.15)
LINT_CNTR_IMG  ?= golangci/golangci-lint:v2.15
LINT_CNTR_CMD  ?= golangci-lint run -v --timeout=5m

#? DOCS_CNTR_IMG The mkdocs image to use (default: harbor.nbfc.io/nubificus/urunc/mkdocs:latest)
DOCS_CNTR_IMG  ?= harbor.nbfc.io/nubificus/urunc/mkdocs:latest

#? URUNC_DEPLOY_IMG Name and tag of the urunc-deploy image (default: urunc-deploy:latest)
URUNC_DEPLOY_IMG ?= urunc-deploy:latest
URUNC_DEPLOY_DOCKERFILE := $(CURDIR)/deployment/urunc-deploy/Dockerfile

# Install dependencies variables
#
# If we have already built either static or dynamic version of urunc
# we do not have to rebuild it, but instead we can use whichever
# version is available to install it. However, the dynamic version
# has always a preference.
INSTALL_DEPS   =  $(shell test -e $(URUNC_BIN)_static_$(ARCH) \
                          && echo $(URUNC_BIN)_static_$(ARCH) && exit \
                          || test -e $(URUNC_BIN)_dynamic_$(ARCH) \
                             && echo $(URUNC_BIN)_dynamic_$(ARCH) \
                             || echo $(URUNC_BIN)_static_$(ARCH))

INSTALL_DEPS   += $(shell test -e $(SHIM_BIN)_static_$(ARCH) \
                          && echo $(SHIM_BIN)_static_$(ARCH) && exit \
                          || test -e $(SHIM_BIN)_dynamic_$(ARCH) \
                             && echo $(SHIM_BIN)_dynamic_$(ARCH) \
                             || echo $(SHIM_BIN)_static_$(ARCH))

# Main Building rules
#
# By default we opt to build static binaries targeting the host architecture.
# However, we build shim as a dynamically-linked binary.

## default Build shim and urunc statically for host arch.(default).
.PHONY: default
default: static

## static Build urunc and containerd shim statically for host arch.
.PHONY: static
static: urunc_static shim_static

## dynamic Build urunc and containerd shim dynamically-linked for host arch.
.PHONY: dynamic
dynamic: urunc_dynamic shim_dynamic

## urunc_static Build urunc and containerd shim statically for host arch.
.PHONY: urunc_static
urunc_static: $(URUNC_BIN)_static_$(ARCH)

## shim_static Build containerd shim statically for host arch.
.PHONY: shim_static
shim_static: $(SHIM_BIN)_static_$(ARCH)

## urunc_dynamic Build urunc and containerd shim dynamically for host arch.
.PHONY: urunc_dynamic
urunc_dynamic: $(URUNC_BIN)_dynamic_$(ARCH)

## shim_dynamic Build containerd shim dynamically for host arch.
.PHONY: shim_dynamic
shim_dynamic: $(SHIM_BIN)_dynamic_$(ARCH)

## dynamic Build urunc and containerd shim dynamically-linked for host arch.
.PHONY: dynamic
dynamic: $(URUNC_BIN)_dynamic_$(ARCH) $(SHIM_BIN)_dynamic_$(ARCH)

## all Build shim and urunc statically for all amd64 and aarch64
.PHONY: all
all: $(SHIM_BIN)_static_arm64 $(SHIM_BIN)_static_amd64 $(URUNC_BIN)_static_amd64 $(URUNC_BIN)_static_arm64

# Just an alias for $(VENDOR_DIR) for easy invocation
## prepare Run go mod tidy, vendor, and verify.
prepare: $(VENDOR_DIR)

# Add tidy as order-only prerequisite. In that way, since tidy does not
# produce any file and executes all the time, we avoid the execution
# of $(VENDOR_DIR) rule, if the file already exists
$(VENDOR_DIR):
	$(GO) mod tidy
	$(GO) mod vendor
	$(GO) mod verify

# Add tidy and as order-only prerequisite. In that way, since tidy and
# vendor do not produce any file and execute all the time,
# we avoid the rebuilding of urunc if it has previously built and the
# source files have not changed.
$(URUNC_BIN)_static_%: $(URUNC_SRC) | prepare
	$(GO_FLAGS) GOARCH=$* $(CGO) $(GO) build \
		-tags "$(BUILD_TAGS)" \
		-ldflags "$(LDFLAGS_COMMON) $(LDFLAGS_EXTERNAL) $(LDFLAGS_STATIC) $(LDFLAGS_OPT)" \
		-o $(URUNC_BIN)_static_$* $(CURDIR)/cmd/urunc

$(URUNC_BIN)_dynamic_%: $(URUNC_SRC) | prepare
	$(GO_FLAGS) GOARCH=$* $(GO) build \
		-ldflags "$(LDFLAGS_COMMON) $(LDFLAGS_OPT)" \
		-o $(URUNC_BIN)_dynamic_$* $(CURDIR)/cmd/urunc

$(SHIM_BIN)_static_%: $(SHIM_SRC) | prepare
	@sed -i 's/DefaultCommand = "runc"/DefaultCommand = "urunc"/g' \
		$(VENDOR_DIR)/github.com/containerd/go-runc/runc.go
	GOARCH=$* $(NOCGO) $(GO) build \
		-ldflags "$(LDFLAGS_STATIC) $(LDFLAGS_OPT)" \
		-o $(SHIM_BIN)_static_$* $(CURDIR)/cmd/containerd-shim-urunc-v2

$(SHIM_BIN)_dynamic_%: $(SHIM_SRC) | prepare
	@sed -i 's/DefaultCommand = "runc"/DefaultCommand = "urunc"/g' \
		$(VENDOR_DIR)/github.com/containerd/go-runc/runc.go
	GOARCH=$* $(GO) build \
		-o $(SHIM_BIN)_dynamic_$* $(CURDIR)/cmd/containerd-shim-urunc-v2

## install Install urunc and shim in PREFIX
.PHONY: install
install: $(INSTALL_DEPS)
	install -D -m0755 $(word 1,$^) $(PREFIX)/urunc
	install -D -m0755 $(word 2,$^) $(PREFIX)/containerd-shim-urunc-v2

## uninstall Remove urunc and shim from PREFIX
.PHONY: uninstall
uninstall:
	rm -f $(PREFIX)/urunc
	rm -f $(PREFIX)/containerd-shim-urunc-v2

## distclean Remove build and vendor directories
.PHONY: distclean
distclean: clean
	rm -fr $(VENDOR_DIR)

## clean build directory
.PHONY: clean
clean:
	rm -fr $(BUILD_DIR)

# Linting targets
## lint Run the lint test using a golang container
.PHONY: lint
lint:
	$(CNTR_TOOL) $(LINT_CNTR_OPTS) $(LINT_CNTR_IMG) $(LINT_CNTR_CMD)

# Docs targets
## docs Build and serve urunc's docs locally
.PHONY: docs
docs:
	mkdocs serve

## docs_container Build and serve urunc's docs locally using a container
.PHONY: docs_container
docs_container:
	$(CNTR_TOOL) $(CNTR_OPTS) -p 127.0.0.1:8000:8000 -v $${PWD}:/docs $(DOCS_CNTR_IMG)

# Deployment targets
#
# The urunc-deploy image must be built from the repository root and needs
# COMMIT as a build-arg, otherwise the embedded version has no commit.
## urunc_deploy Build the urunc-deploy container image for ARCH.
.PHONY: urunc_deploy
urunc_deploy:
	$(CNTR_TOOL) build \
		--platform linux/$(ARCH) \
		--build-arg COMMIT=$(COMMIT) \
		-f $(URUNC_DEPLOY_DOCKERFILE) \
		-t $(URUNC_DEPLOY_IMG) \
		$(CURDIR)

# Testing targets
## test Run all tests
.PHONY: test
test: unittest e2etest

## unittest Run all unit tests, as root
# The few cases that can not pass as root skip themselves. unittest_nonroot
# runs them.
.PHONY: unittest
unittest: require_root test_unikontainers test_initrd test_confinedfd test_metrics test_network test_hypervisors test_unikernels test_shim

## unittest_nonroot Run the unit tests that need no root
# Tests that need root have names ending with AsRoot.
.PHONY: unittest_nonroot
unittest_nonroot:
	@echo "Unit testing without the tests that need root"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/... ./internal/... -skip='AsRoot$$' -v
	@echo " "

## unittest_root Run only the unit tests that need root, as root
.PHONY: unittest_root
unittest_root: require_root
	@echo "Unit testing as root"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/... ./internal/... -run='AsRoot$$' -v
	@echo " "

# require_root fails when make does not run as root.
.PHONY: require_root
require_root:
	@if [ "$$(id -u)" -ne 0 ]; then echo "$(MAKECMDGOALS) must run as root"; exit 1; fi

## e2etest Run all end-to-end tests
.PHONY: e2etest
e2etest: test_nerdctl test_ctr test_crictl test_docker

## test_unikontainers Run unit tests for unikontainers package
test_unikontainers:
	@echo "Unit testing in unikontainers"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/unikontainers -v
	@echo " "

## test_initrd Run unit tests for initrd package
.PHONY: test_initrd
test_initrd:
	@echo "Unit testing in initrd"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/unikontainers/initrd -v
	@echo " "

## test_confinedfd Run unit tests for confinedfd package
.PHONY: test_confinedfd
test_confinedfd:
	@echo "Unit testing in confinedfd"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/unikontainers/internal/confinedfd -v
	@echo " "

## test_metrics Run unit tests for metrics package
test_metrics:
	@echo "Unit testing in internal/metrics"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./internal/metrics -v
	@echo " "

## test_network Run unit tests for network package
test_network:
	@echo "Unit testing in pkg/network"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/network -v
	@echo " "

## test_hypervisors Run unit tests for hypervisors package
test_hypervisors:
	@echo "Unit testing in hypervisors"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/unikontainers/hypervisors -v
	@echo " "

## test_unikernels Run unit tests for unikernels package
test_unikernels:
	@echo "Unit testing in unikernels"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/unikontainers/unikernels -v
	@echo " "

## test_shim Run unit tests for the containerd shim package
test_shim:
	@echo "Unit testing in containerd-shim"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/containerd-shim/containerd -v
	@echo " "

## fuzz Run every Go fuzz target for FUZZTIME
.PHONY: fuzz
fuzz: fuzz_unikontainers_GetUnikernelConfig fuzz_unikontainers_UruncConfigFromMap fuzz_shim_FetchUruncAnnotations fuzz_shim_PatchConfigJSON

## fuzz_unikontainers_[name] Run the fuzz target Fuzz[name] of the unikontainers package
.PHONY: fuzz_unikontainers_%
fuzz_unikontainers_%:
	@echo "Fuzzing Fuzz$* in unikontainers"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/unikontainers -run='^$$' -fuzz='^Fuzz$*$$' -fuzztime=$(FUZZTIME) -v
	@echo " "

## fuzz_shim_[name] Run the fuzz target Fuzz[name] of the containerd shim package
.PHONY: fuzz_shim_%
fuzz_shim_%:
	@echo "Fuzzing Fuzz$* in the containerd shim"
	@GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./pkg/containerd-shim/containerd -run='^$$' -fuzz='^Fuzz$*$$' -fuzztime=$(FUZZTIME) -v
	@echo " "

## test_nerdctl Run all end-to-end tests with nerdctl
.PHONY: test_nerdctl
test_nerdctl:
	@echo "Testing nerdctl"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -run TestE2E -v --ginkgo.v --ginkgo.focus="Nerdctl" $(GINKGO_SKIP)
	@echo " "

## test_ctr Run all end-to-end tests with ctr
.PHONY: test_ctr
test_ctr:
	@echo "Testing ctr"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -run TestE2E -v --ginkgo.v --ginkgo.focus="Ctr" $(GINKGO_SKIP)
	@echo " "

## test_crictl Run all end-to-end tests with crictl
.PHONY: test_crictl
test_crictl:
	@echo "Testing crictl"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -run TestE2E -v --ginkgo.v --ginkgo.focus="Crictl" $(GINKGO_SKIP)
	@echo " "

## test_docker Run all end-to-end tests with docker
.PHONY: test_docker
test_docker:
	@echo "Testing docker"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -run TestE2E -v --ginkgo.v --ginkgo.focus="Docker" $(GINKGO_SKIP)
	@echo " "

## test_nerdctl_[pattern] Run all end-to-end tests with nerdctl that match pattern
.PHONY: test_nerdctl_%
test_nerdctl_%:
	@echo "Testing nerdctl"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -v --ginkgo.v -run TestE2E --ginkgo.focus="Nerdctl.*$*" $(GINKGO_SKIP)
	@echo " "

## test_ctr_[pattern] Run all end-to-end tests with ctr that match pattern
.PHONY: test_ctr_%
test_ctr_%:
	@echo "Testing ctr"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -v --ginkgo.v -run TestE2E --ginkgo.focus="Ctr.*$*" $(GINKGO_SKIP)
	@echo " "

## test_crictl_[pattern] Run all end-to-end tests with crictl that match pattern
.PHONY: test_crictl_%
test_crictl_%:
	@echo "Testing crictl"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -v --ginkgo.v -run TestE2E --ginkgo.focus="Crictl.*$*" $(GINKGO_SKIP)
	@echo " "

## test_docker_[pattern] Run all end-to-end tests with docker that match pattern
.PHONY: test_docker_%
test_docker_%:
	@echo "Testing docker"
	@URUNC_E2E_TEST_KEEP_IMAGES=$(URUNC_E2E_TEST_KEEP_IMAGES) GOFLAGS=$(TEST_FLAGS) $(GO) test $(TEST_OPTS) ./tests/e2e -v --ginkgo.v -run TestE2E --ginkgo.focus="Docker.*$*" $(GINKGO_SKIP)
	@echo " "

## help Show this help message
help:
	@echo 'Usage: make <target> <flags>'
	@echo 'Targets:'
	@grep -w "^##" $(MAKEFILE_LIST) | sed -n 's/^## /\t/p' | sed -n 's/ /\@/p' | column -s '\@' -t
	@echo 'Flags:'
	@grep -w "^#?" $(MAKEFILE_LIST) | sed -n 's/^#? /\t/p' | sed -n 's/ /\@/p' | column -s '\@' -t
