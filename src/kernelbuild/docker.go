package kernelbuild

import (
	"fmt"
	"os/exec"
	"strings"
)

// DockerRunner describes how Docker commands should be executed.
type DockerRunner struct {
	Prefix   []string
	Rootless bool
}

// UsesSudo reports whether this runner invokes Docker through sudo.
func (r DockerRunner) UsesSudo() bool {
	return len(r.Prefix) > 0 && r.Prefix[0] == "sudo"
}

// Description returns the command prefix used for Docker invocations.
func (r DockerRunner) Description() string {
	if r.UsesSudo() {
		return "sudo docker"
	}
	return "docker"
}

// Mode returns the Docker daemon mode detected by docker info.
func (r DockerRunner) Mode() string {
	if r.Rootless {
		return "rootless"
	}
	return "rootful"
}

// Command creates a Docker command using the detected runner.
func (r DockerRunner) Command(args ...string) *exec.Cmd {
	if r.UsesSudo() {
		return exec.Command("sudo", append([]string{"docker"}, args...)...)
	}
	return exec.Command("docker", args...)
}

// ContainerRunArgs returns docker run options needed for this Docker mode.
func (r DockerRunner) ContainerRunArgs(username string) []string {
	if !r.Rootless {
		return nil
	}
	return []string{
		"--user", "0:0",
		"-e", "HOME=/home/" + username,
	}
}

type dockerCommandRunner func(name string, args ...string) (string, error)

func commandCombinedOutput(name string, args ...string) (string, error) {
	output, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func detectDockerRunnerWith(run dockerCommandRunner) (DockerRunner, error) {
	infoArgs := []string{"info", "--format", "{{json .SecurityOptions}}"}

	output, dockerErr := run("docker", infoArgs...)
	if dockerErr == nil {
		return DockerRunner{
			Rootless: strings.Contains(output, "name=rootless"),
		}, nil
	}

	output, sudoErr := run("sudo", append([]string{"docker"}, infoArgs...)...)
	if sudoErr == nil {
		return DockerRunner{
			Prefix:   []string{"sudo"},
			Rootless: strings.Contains(output, "name=rootless"),
		}, nil
	}

	return DockerRunner{}, fmt.Errorf(
		"cannot connect to Docker with either docker or sudo docker\n"+
			"docker error: %v\n"+
			"sudo docker error: %v",
		dockerErr,
		sudoErr,
	)
}

// DetectDockerRunner chooses how this process should invoke Docker.
//
// Plain docker is tried first so rootless Docker, Docker contexts, and
// DOCKER_HOST work without needing docker-group membership. sudo docker is
// only a fallback for rootful installations that require it.
func DetectDockerRunner() (DockerRunner, error) {
	return detectDockerRunnerWith(commandCombinedOutput)
}
