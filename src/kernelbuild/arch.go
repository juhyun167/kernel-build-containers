package kernelbuild

// ArchConfig holds architecture-specific build configuration.
type ArchConfig struct {
	KernelArch   string // ARCH= value for make (e.g. "x86_64", "arm64")
	CrossCompile string // CROSS_COMPILE= prefix (empty for native)
	Defconfig    string // path to default defconfig
	ImagePath    string // path to compressed kernel image
}

// NormalizeHostArch maps common host/container architecture names to dpkg names.
func NormalizeHostArch(arch string) string {
	switch arch {
	case "amd64", "x86_64":
		return "amd64"
	case "arm64", "aarch64":
		return "arm64"
	default:
		return arch
	}
}

// ResolveArchConfig returns build configuration for the given container and target.
func ResolveArchConfig(containerArch, target string) ArchConfig {
	containerArch = NormalizeHostArch(containerArch)
	cfg := ArchConfig{}
	switch target {
	case "arm64":
		cfg.KernelArch = "arm64"
		cfg.Defconfig = "arch/arm64/configs/defconfig"
		cfg.ImagePath = "arch/arm64/boot/Image"
		if containerArch != "arm64" {
			cfg.CrossCompile = "aarch64-linux-gnu-"
		}
	default: // x86_64
		cfg.KernelArch = "x86_64"
		cfg.Defconfig = "arch/x86/configs/x86_64_defconfig"
		cfg.ImagePath = "arch/x86/boot/bzImage"
		if containerArch != "amd64" {
			cfg.CrossCompile = "x86_64-linux-gnu-"
		}
	}
	return cfg
}

// GoArchToTarget maps Go's GOARCH values to kernel target names.
func GoArchToTarget(goarch string) string {
	switch goarch {
	case "arm64":
		return "arm64"
	default:
		return "x86_64"
	}
}
