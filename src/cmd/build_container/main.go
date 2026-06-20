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

	useSudo := kernelbuild.UserNeedsSudo()
	if useSudo {
		fmt.Println("Hey, we gonna use sudo for running docker")
	} else {
		fmt.Println("Hey, you are in docker group, sudo is not needed")
	}

	builds, err := kernelbuild.SelectContainerBuilds(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		kernelbuild.ShowContainerBuildHelp(os.Stderr, os.Args[0])
		os.Exit(1)
	}

	if len(os.Args) == 1 {
		fmt.Println("Building all gcc and clang containers")
	} else if builds[0].Compiler == "clang" {
		fmt.Printf("CLANG_VERSION is set to: %d\n", builds[0].Requested)
	} else {
		fmt.Printf("GCC_VERSION is set to: %d\n", builds[0].Requested)
	}

	identity, err := kernelbuild.CurrentHostIdentity()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	for _, build := range builds {
		if err := kernelbuild.BuildContainer(build, identity, useSudo); err != nil {
			fmt.Fprintf(os.Stderr, "Error: failed to build %s: %v\n", build.ImageTag(), err)
			os.Exit(1)
		}
	}
}
