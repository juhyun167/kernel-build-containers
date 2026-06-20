package tests

import (
	"reflect"
	"testing"

	"kernel-build-containers/src/kernelbuild"
)

func TestSelectContainerBuildsAll(t *testing.T) {
	builds, err := kernelbuild.SelectContainerBuilds(nil)
	if err != nil {
		t.Fatalf("SelectContainerBuilds(nil) returned error: %v", err)
	}
	if got, want := len(builds), 17; got != want {
		t.Fatalf("len(builds) = %d, want %d", got, want)
	}
	if got, want := builds[0].ImageTag(), "kernel-build-container:gcc-4.9"; got != want {
		t.Fatalf("first image tag = %q, want %q", got, want)
	}
	if got, want := builds[len(builds)-1].ImageTag(), "kernel-build-container:clang-17"; got != want {
		t.Fatalf("last image tag = %q, want %q", got, want)
	}
}

func TestSelectContainerBuildsSpecificGCC(t *testing.T) {
	builds, err := kernelbuild.SelectContainerBuilds([]string{"gcc-4"})
	if err != nil {
		t.Fatalf("SelectContainerBuilds(gcc-4) returned error: %v", err)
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

func TestSelectContainerBuildsRejectsInvalidInput(t *testing.T) {
	tests := [][]string{
		{"gcc-3"},
		{"gcc-15"},
		{"clang-11"},
		{"clang-18"},
		{"gcc-4.9"},
		{"gcc"},
		{"gcc-11", "clang-16"},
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

	got := kernelbuild.DockerBuildArgs(builds[0], identity)
	want := []string{
		"build",
		"--build-arg", "GCC_VERSION=11",
		"--build-arg", "UBUNTU_VERSION=22.04",
		"--build-arg", "UNAME=builder",
		"--build-arg", "UID=1000",
		"--build-arg", "GNAME=builders",
		"--build-arg", "GID=1000",
		"-t", "kernel-build-container:gcc-11",
		".",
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

	got := kernelbuild.DockerBuildArgs(builds[0], identity)
	want := []string{
		"build",
		"--build-arg", "CLANG_VERSION=15",
		"--build-arg", "GCC_VERSION=13",
		"--build-arg", "UBUNTU_VERSION=23.04",
		"--build-arg", "UNAME=builder",
		"--build-arg", "UID=1000",
		"--build-arg", "GNAME=builders",
		"--build-arg", "GID=1000",
		"-t", "kernel-build-container:clang-15",
		".",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DockerBuildArgs(clang-15) = %#v, want %#v", got, want)
	}
}
