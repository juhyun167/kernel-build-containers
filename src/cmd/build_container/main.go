package main

import (
	"fmt"
	"os"

	"kernel-build-containers/src/kernelbuild"
)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "-h" || os.Args[1] == "--help") {
		kernelbuild.ShowContainerBuildHelp(os.Stdout, os.Args[0])
		return
	}

	builds, err := kernelbuild.SelectContainerBuilds(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		kernelbuild.ShowContainerBuildHelp(os.Stderr, os.Args[0])
		os.Exit(1)
	}

	docker, err := kernelbuild.DetectDockerRunner()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Using Docker via %s (%s)\n", docker.Description(), docker.Mode())

	identity, err := kernelbuild.CurrentHostIdentity()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	for _, build := range builds {
		if err := kernelbuild.BuildContainer(build, identity, docker); err != nil {
			fmt.Fprintf(os.Stderr, "Error: failed to build %s: %v\n", build.ImageTag(), err)
			os.Exit(1)
		}
	}
}
