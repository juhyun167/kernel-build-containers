package tests

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kernel-build-containers/src/kernelbuild"
)

func TestSelectContainerBuildsSpecificGCC(t *testing.T) {
	builds, err := kernelbuild.SelectContainerBuilds([]string{"gcc-4.9"})
	if err != nil {
		t.Fatalf("SelectContainerBuilds(gcc-4.9) returned error: %v", err)
	}
	if got, want := len(builds), 1; got != want {
		t.Fatalf("len(builds) = %d, want %d", got, want)
	}
	build := builds[0]
	if got, want := build.GCCVersion, "4.9"; got != want {
		t.Fatalf("GCCVersion = %q, want %q", got, want)
	}
	if got, want := build.UbuntuVersion, "16.04"; got != want {
		t.Fatalf("UbuntuVersion = %q, want %q", got, want)
	}
	if got, want := build.ImageTag(), "kernel-build-container:gcc-4.9"; got != want {
		t.Fatalf("ImageTag = %q, want %q", got, want)
	}
}

func TestSelectContainerBuildsCommaSeparatedList(t *testing.T) {
	builds, err := kernelbuild.SelectContainerBuilds([]string{"gcc-4.9,gcc-11,clang-15"})
	if err != nil {
		t.Fatalf("SelectContainerBuilds(comma list) returned error: %v", err)
	}
	if got, want := len(builds), 3; got != want {
		t.Fatalf("len(builds) = %d, want %d", got, want)
	}

	tags := []string{
		builds[0].ImageTag(),
		builds[1].ImageTag(),
		builds[2].ImageTag(),
	}
	want := []string{
		"kernel-build-container:gcc-4.9",
		"kernel-build-container:gcc-11",
		"kernel-build-container:clang-15",
	}
	if !reflect.DeepEqual(tags, want) {
		t.Fatalf("selected image tags = %#v, want %#v", tags, want)
	}
}

func TestSelectContainerBuildsSpecificClang(t *testing.T) {
	builds, err := kernelbuild.SelectContainerBuilds([]string{"clang-16"})
	if err != nil {
		t.Fatalf("SelectContainerBuilds(clang-16) returned error: %v", err)
	}
	if got, want := len(builds), 1; got != want {
		t.Fatalf("len(builds) = %d, want %d", got, want)
	}
	build := builds[0]
	if got, want := build.ClangVersion, "16"; got != want {
		t.Fatalf("ClangVersion = %q, want %q", got, want)
	}
	if got, want := build.GCCVersion, "14"; got != want {
		t.Fatalf("GCCVersion = %q, want %q", got, want)
	}
	if got, want := build.UbuntuVersion, "24.04"; got != want {
		t.Fatalf("UbuntuVersion = %q, want %q", got, want)
	}
}

func TestSelectContainerBuildsSpecificGCC13UsesSupportedUbuntu(t *testing.T) {
	builds, err := kernelbuild.SelectContainerBuilds([]string{"gcc-13"})
	if err != nil {
		t.Fatalf("SelectContainerBuilds(gcc-13) returned error: %v", err)
	}
	if got, want := builds[0].UbuntuVersion, "24.04"; got != want {
		t.Fatalf("UbuntuVersion = %q, want %q", got, want)
	}
}

func TestSelectContainerBuildsRejectsInvalidInput(t *testing.T) {
	tests := [][]string{
		nil,
		{"gcc-3"},
		{"gcc-15"},
		{"clang-11"},
		{"clang-18"},
		{"gcc-4"},
		{"gcc"},
		{"gcc-11", "clang-16"},
		{"gcc-11,clang-16 "},
		{"gcc-11, clang-16"},
		{"gcc-11,"},
		{",gcc-11"},
		{"gcc-11,gcc-15"},
	}

	for _, args := range tests {
		if _, err := kernelbuild.SelectContainerBuilds(args); err == nil {
			t.Fatalf("SelectContainerBuilds(%v) returned nil error", args)
		}
	}
}

func TestDockerBuildArgsGCC(t *testing.T) {
	identity := kernelbuild.HostIdentity{
		Username:  "builder",
		UID:       "1000",
		GroupName: "builders",
		GID:       "1000",
	}
	builds, err := kernelbuild.SelectContainerBuilds([]string{"gcc-11"})
	if err != nil {
		t.Fatalf("SelectContainerBuilds(gcc-11) returned error: %v", err)
	}

	got := kernelbuild.DockerBuildArgs(builds[0], identity, "/tmp/kernel-build-context")
	want := []string{
		"build",
		"--build-arg", "GCC_VERSION=11",
		"--build-arg", "UBUNTU_VERSION=22.04",
		"--build-arg", "UNAME=builder",
		"--build-arg", "UID=1000",
		"--build-arg", "GNAME=builders",
		"--build-arg", "GID=1000",
		"-t", "kernel-build-container:gcc-11",
		"/tmp/kernel-build-context",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DockerBuildArgs(gcc-11) = %#v, want %#v", got, want)
	}
}

func TestDockerBuildArgsClang(t *testing.T) {
	identity := kernelbuild.HostIdentity{
		Username:  "builder",
		UID:       "1000",
		GroupName: "builders",
		GID:       "1000",
	}
	builds, err := kernelbuild.SelectContainerBuilds([]string{"clang-15"})
	if err != nil {
		t.Fatalf("SelectContainerBuilds(clang-15) returned error: %v", err)
	}

	got := kernelbuild.DockerBuildArgs(builds[0], identity, "/tmp/kernel-build-context")
	want := []string{
		"build",
		"--build-arg", "CLANG_VERSION=15",
		"--build-arg", "GCC_VERSION=13",
		"--build-arg", "UBUNTU_VERSION=24.04",
		"--build-arg", "UNAME=builder",
		"--build-arg", "UID=1000",
		"--build-arg", "GNAME=builders",
		"--build-arg", "GID=1000",
		"-t", "kernel-build-container:clang-15",
		"/tmp/kernel-build-context",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DockerBuildArgs(clang-15) = %#v, want %#v", got, want)
	}
}

func TestEmbeddedContainerDockerfile(t *testing.T) {
	dockerfile := kernelbuild.EmbeddedContainerDockerfile()
	required := []string{
		"ARG UBUNTU_VERSION=22.04",
		"FROM ubuntu:${UBUNTU_VERSION} AS base",
		"ARG GCC_VERSION",
		"ARG CLANG_VERSION",
		"CMD [\"bash\"]",
	}

	for _, text := range required {
		if !strings.Contains(dockerfile, text) {
			t.Fatalf("embedded Dockerfile does not contain %q", text)
		}
	}
}

func TestWriteContainerBuildContext(t *testing.T) {
	contextDir, cleanup, err := kernelbuild.WriteContainerBuildContext()
	if err != nil {
		t.Fatalf("WriteContainerBuildContext returned error: %v", err)
	}
	defer cleanup()

	data, err := os.ReadFile(filepath.Join(contextDir, "Dockerfile"))
	if err != nil {
		t.Fatalf("failed to read temporary Dockerfile: %v", err)
	}
	if got, want := string(data), kernelbuild.EmbeddedContainerDockerfile(); got != want {
		t.Fatalf("temporary Dockerfile does not match embedded Dockerfile")
	}
}
