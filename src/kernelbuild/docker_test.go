package kernelbuild

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDetectDockerRunnerPrefersPlainDocker(t *testing.T) {
	var calls []string
	runner, err := detectDockerRunnerWith(func(name string, args ...string) (string, error) {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		if name != "docker" {
			t.Fatalf("unexpected fallback to %q", name)
		}
		return `["name=seccomp,profile=builtin","name=rootless","name=cgroupns"]`, nil
	})
	if err != nil {
		t.Fatalf("detectDockerRunnerWith returned error: %v", err)
	}
	if runner.UsesSudo() {
		t.Fatalf("runner should not use sudo")
	}
	if !runner.Rootless {
		t.Fatalf("runner should detect rootless Docker")
	}
	if got, want := calls, []string{`docker info --format {{json .SecurityOptions}}`}; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %#v, want %#v", got, want)
	}
}

func TestDetectDockerRunnerFallsBackToSudoDocker(t *testing.T) {
	var calls []string
	runner, err := detectDockerRunnerWith(func(name string, args ...string) (string, error) {
		calls = append(calls, strings.Join(append([]string{name}, args...), " "))
		if name == "docker" {
			return "", errors.New("permission denied")
		}
		return `["name=seccomp,profile=builtin"]`, nil
	})
	if err != nil {
		t.Fatalf("detectDockerRunnerWith returned error: %v", err)
	}
	if !runner.UsesSudo() {
		t.Fatalf("runner should use sudo")
	}
	if runner.Rootless {
		t.Fatalf("runner should detect rootful Docker")
	}

	want := []string{
		`docker info --format {{json .SecurityOptions}}`,
		`sudo docker info --format {{json .SecurityOptions}}`,
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
}

func TestDetectDockerRunnerReportsBothFailures(t *testing.T) {
	_, err := detectDockerRunnerWith(func(name string, args ...string) (string, error) {
		return "", errors.New(name + " failed")
	})
	if err == nil {
		t.Fatalf("detectDockerRunnerWith returned nil error")
	}
	msg := err.Error()
	for _, text := range []string{"docker failed", "sudo failed"} {
		if !strings.Contains(msg, text) {
			t.Fatalf("error %q does not contain %q", msg, text)
		}
	}
}

func TestDockerRunnerCommand(t *testing.T) {
	cmd := (DockerRunner{}).Command("ps", "-q")
	if got, want := cmd.Args, []string{"docker", "ps", "-q"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("plain command args = %#v, want %#v", got, want)
	}

	cmd = (DockerRunner{Prefix: []string{"sudo"}}).Command("ps", "-q")
	if got, want := cmd.Args, []string{"sudo", "docker", "ps", "-q"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sudo command args = %#v, want %#v", got, want)
	}
}

func TestDockerRunnerContainerRunArgs(t *testing.T) {
	if got := (DockerRunner{}).ContainerRunArgs("builder"); got != nil {
		t.Fatalf("rootful container run args = %#v, want nil", got)
	}

	got := (DockerRunner{Rootless: true}).ContainerRunArgs("builder")
	want := []string{"--user", "0:0", "-e", "HOME=/home/builder"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rootless container run args = %#v, want %#v", got, want)
	}
}
