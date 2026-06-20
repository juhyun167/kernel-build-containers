package tests

import (
	"testing"

	"kernel-build-containers/src/kernelbuild"
)

func TestResolveArchConfigMatrix(t *testing.T) {
	tests := []struct {
		name         string
		container    string
		target       string
		kernelArch   string
		crossCompile string
		imagePath    string
	}{
		{
			name:       "x86_64 on x86_64",
			container:  "amd64",
			target:     "x86_64",
			kernelArch: "x86_64",
			imagePath:  "arch/x86/boot/bzImage",
		},
		{
			name:         "arm64 on x86_64",
			container:    "amd64",
			target:       "arm64",
			kernelArch:   "arm64",
			crossCompile: "aarch64-linux-gnu-",
			imagePath:    "arch/arm64/boot/Image",
		},
		{
			name:       "arm64 on arm64",
			container:  "arm64",
			target:     "arm64",
			kernelArch: "arm64",
			imagePath:  "arch/arm64/boot/Image",
		},
		{
			name:         "x86_64 on arm64",
			container:    "arm64",
			target:       "x86_64",
			kernelArch:   "x86_64",
			crossCompile: "x86_64-linux-gnu-",
			imagePath:    "arch/x86/boot/bzImage",
		},
		{
			name:         "aarch64 alias",
			container:    "aarch64",
			target:       "x86_64",
			kernelArch:   "x86_64",
			crossCompile: "x86_64-linux-gnu-",
			imagePath:    "arch/x86/boot/bzImage",
		},
		{
			name:         "x86_64 alias",
			container:    "x86_64",
			target:       "arm64",
			kernelArch:   "arm64",
			crossCompile: "aarch64-linux-gnu-",
			imagePath:    "arch/arm64/boot/Image",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := kernelbuild.ResolveArchConfig(tt.container, tt.target)
			if got.KernelArch != tt.kernelArch {
				t.Fatalf("KernelArch = %q, want %q", got.KernelArch, tt.kernelArch)
			}
			if got.CrossCompile != tt.crossCompile {
				t.Fatalf("CrossCompile = %q, want %q", got.CrossCompile, tt.crossCompile)
			}
			if got.ImagePath != tt.imagePath {
				t.Fatalf("ImagePath = %q, want %q", got.ImagePath, tt.imagePath)
			}
		})
	}
}

func TestGoArchToTarget(t *testing.T) {
	tests := map[string]string{
		"amd64": "x86_64",
		"arm64": "arm64",
		"386":   "x86_64",
	}

	for goarch, want := range tests {
		if got := kernelbuild.GoArchToTarget(goarch); got != want {
			t.Fatalf("GoArchToTarget(%q) = %q, want %q", goarch, got, want)
		}
	}
}
