package kernelbuild

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

//go:embed container.Dockerfile
var containerDockerfile string

const (
	MinGCCVersion   = 4
	MaxGCCVersion   = 14
	MinClangVersion = 12
	MaxClangVersion = 17
)

// ContainerBuild describes one compiler container image build.
type ContainerBuild struct {
	Compiler      string
	Requested     int
	GCCVersion    string
	ClangVersion  string
	UbuntuVersion string
}

// HostIdentity is passed into Docker build args so the image user matches the host user.
type HostIdentity struct {
	Username  string
	UID       string
	GroupName string
	GID       string
}

var gccContainerBuilds = []ContainerBuild{
	{Compiler: "gcc", Requested: 4, GCCVersion: "4.9", UbuntuVersion: "16.04"},
	{Compiler: "gcc", Requested: 5, GCCVersion: "5", UbuntuVersion: "16.04"},
	{Compiler: "gcc", Requested: 6, GCCVersion: "6", UbuntuVersion: "18.04"},
	{Compiler: "gcc", Requested: 7, GCCVersion: "7", UbuntuVersion: "18.04"},
	{Compiler: "gcc", Requested: 8, GCCVersion: "8", UbuntuVersion: "20.04"},
	{Compiler: "gcc", Requested: 9, GCCVersion: "9", UbuntuVersion: "20.04"},
	{Compiler: "gcc", Requested: 10, GCCVersion: "10", UbuntuVersion: "20.04"},
	{Compiler: "gcc", Requested: 11, GCCVersion: "11", UbuntuVersion: "22.04"},
	{Compiler: "gcc", Requested: 12, GCCVersion: "12", UbuntuVersion: "22.04"},
	{Compiler: "gcc", Requested: 13, GCCVersion: "13", UbuntuVersion: "23.04"},
	{Compiler: "gcc", Requested: 14, GCCVersion: "14", UbuntuVersion: "24.04"},
}

var clangContainerBuilds = []ContainerBuild{
	{Compiler: "clang", Requested: 12, ClangVersion: "12", GCCVersion: "11", UbuntuVersion: "22.04"},
	{Compiler: "clang", Requested: 13, ClangVersion: "13", GCCVersion: "11", UbuntuVersion: "22.04"},
	{Compiler: "clang", Requested: 14, ClangVersion: "14", GCCVersion: "12", UbuntuVersion: "22.04"},
	{Compiler: "clang", Requested: 15, ClangVersion: "15", GCCVersion: "13", UbuntuVersion: "23.04"},
	{Compiler: "clang", Requested: 16, ClangVersion: "16", GCCVersion: "14", UbuntuVersion: "24.04"},
	{Compiler: "clang", Requested: 17, ClangVersion: "17", GCCVersion: "14", UbuntuVersion: "24.04"},
}

// ImageTag returns the Docker image tag produced by this build.
func (cfg ContainerBuild) ImageTag() string {
	if cfg.Compiler == "clang" {
		return "kernel-build-container:clang-" + cfg.ClangVersion
	}
	return "kernel-build-container:gcc-" + cfg.GCCVersion
}

// AllContainerBuilds returns the full GCC then Clang build matrix.
func AllContainerBuilds() []ContainerBuild {
	builds := make([]ContainerBuild, 0, len(gccContainerBuilds)+len(clangContainerBuilds))
	builds = append(builds, gccContainerBuilds...)
	builds = append(builds, clangContainerBuilds...)
	return builds
}

func findContainerBuild(name string) (ContainerBuild, bool) {
	for _, build := range AllContainerBuilds() {
		if build.compilerName() == name {
			return build, true
		}
	}
	return ContainerBuild{}, false
}

func (cfg ContainerBuild) compilerName() string {
	if cfg.Compiler == "clang" {
		return "clang-" + cfg.ClangVersion
	}
	return "gcc-" + cfg.GCCVersion
}

func supportedContainerBuildNames() []string {
	builds := AllContainerBuilds()
	names := make([]string, 0, len(builds))
	for _, build := range builds {
		names = append(names, build.compilerName())
	}
	return names
}

// SelectContainerBuilds resolves one compiler or comma-separated compiler list argument.
func SelectContainerBuilds(args []string) ([]ContainerBuild, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("missing compiler list")
	}
	if len(args) != 1 {
		return nil, fmt.Errorf("expected exactly one compiler list argument; use commas with no spaces")
	}
	if strings.ContainsAny(args[0], " \t\r\n") {
		return nil, fmt.Errorf("spaces are not allowed in the compiler list; use commas with no spaces")
	}

	names := strings.Split(args[0], ",")
	builds := make([]ContainerBuild, 0, len(names))
	for _, name := range names {
		if name == "" {
			return nil, fmt.Errorf("empty compiler name in %q", args[0])
		}
		build, ok := findContainerBuild(name)
		if !ok {
			return nil, fmt.Errorf(
				"unsupported compiler %q (supported: %s)",
				name,
				strings.Join(supportedContainerBuildNames(), ","),
			)
		}
		builds = append(builds, build)
	}

	return builds, nil
}

// ShowContainerBuildHelp writes build_container usage help.
func ShowContainerBuildHelp(w io.Writer, program string) {
	fmt.Fprintf(w, "\nUsage: %s <compiler-list>\n", program)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Build containers for different compiler versions")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Arguments:")
	fmt.Fprintln(w, "  compiler-list    one compiler or comma-separated compilers with no spaces")
	fmt.Fprintf(w, "                   supported: %s\n", strings.Join(supportedContainerBuildNames(), ","))
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintf(w, "  %s gcc-11            # build \"kernel-build-container:gcc-11\"\n", program)
	fmt.Fprintf(w, "  %s gcc-4.9,gcc-11    # build both containers\n", program)
	fmt.Fprintf(w, "  %s clang-15,gcc-12   # build both containers\n", program)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "The command validates the full list before starting any Docker build")
}

func commandOutput(name string, args ...string) (string, error) {
	output, err := exec.Command(name, args...).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// CurrentHostIdentity reads the current host user and group values.
func CurrentHostIdentity() (HostIdentity, error) {
	username, err := commandOutput("id", "-nu")
	if err != nil {
		return HostIdentity{}, fmt.Errorf("failed to read username: %w", err)
	}
	uid, err := commandOutput("id", "-u")
	if err != nil {
		return HostIdentity{}, fmt.Errorf("failed to read uid: %w", err)
	}
	groupName, err := commandOutput("id", "-ng")
	if err != nil {
		return HostIdentity{}, fmt.Errorf("failed to read group name: %w", err)
	}
	gid, err := commandOutput("id", "-g")
	if err != nil {
		return HostIdentity{}, fmt.Errorf("failed to read gid: %w", err)
	}

	return HostIdentity{
		Username:  username,
		UID:       uid,
		GroupName: groupName,
		GID:       gid,
	}, nil
}

// UserNeedsSudo reports whether Docker should be run through sudo.
func UserNeedsSudo() bool {
	output, err := exec.Command("groups").Output()
	if err != nil {
		return true
	}
	return !strings.Contains(string(output), "docker")
}

func dockerCommand(useSudo bool, args ...string) *exec.Cmd {
	if useSudo {
		return exec.Command("sudo", append([]string{"docker"}, args...)...)
	}
	return exec.Command("docker", args...)
}

// EmbeddedContainerDockerfile returns the Dockerfile used by build_container.
func EmbeddedContainerDockerfile() string {
	return containerDockerfile
}

// WriteContainerBuildContext creates a temporary Docker build context containing
// the embedded Dockerfile. Call the returned cleanup function when done.
func WriteContainerBuildContext() (string, func(), error) {
	contextDir, err := os.MkdirTemp("", "kernel-build-container-*")
	if err != nil {
		return "", func() {}, fmt.Errorf("failed to create temporary build context: %w", err)
	}

	cleanup := func() {
		os.RemoveAll(contextDir)
	}

	dockerfilePath := contextDir + string(os.PathSeparator) + "Dockerfile"
	if err := os.WriteFile(dockerfilePath, []byte(containerDockerfile), 0644); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("failed to write embedded Dockerfile: %w", err)
	}

	return contextDir, cleanup, nil
}

// DockerBuildArgs returns the docker build arguments for a compiler container.
func DockerBuildArgs(cfg ContainerBuild, identity HostIdentity, contextDir string) []string {
	args := []string{"build"}
	if cfg.Compiler == "clang" {
		args = append(args,
			"--build-arg", "CLANG_VERSION="+cfg.ClangVersion,
			"--build-arg", "GCC_VERSION="+cfg.GCCVersion,
		)
	} else {
		args = append(args,
			"--build-arg", "GCC_VERSION="+cfg.GCCVersion,
		)
	}

	args = append(args,
		"--build-arg", "UBUNTU_VERSION="+cfg.UbuntuVersion,
		"--build-arg", "UNAME="+identity.Username,
		"--build-arg", "UID="+identity.UID,
		"--build-arg", "GNAME="+identity.GroupName,
		"--build-arg", "GID="+identity.GID,
		"-t", cfg.ImageTag(),
		contextDir,
	)
	return args
}

// BuildContainer runs docker build for one compiler container.
func BuildContainer(cfg ContainerBuild, identity HostIdentity, useSudo bool) error {
	if cfg.Compiler == "clang" {
		fmt.Printf(
			"\nBuilding a container with CLANG_VERSION=%s and GCC_VERSION=%s from UBUNTU_VERSION=%s\n",
			cfg.ClangVersion,
			cfg.GCCVersion,
			cfg.UbuntuVersion,
		)
	} else {
		fmt.Printf(
			"\nBuilding a container with GCC_VERSION=%s from UBUNTU_VERSION=%s\n",
			cfg.GCCVersion,
			cfg.UbuntuVersion,
		)
	}

	contextDir, cleanup, err := WriteContainerBuildContext()
	if err != nil {
		return err
	}
	defer cleanup()

	cmd := dockerCommand(useSudo, DockerBuildArgs(cfg, identity, contextDir)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
