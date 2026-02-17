package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	flag "github.com/spf13/pflag"
)

// needSudo checks if the current user needs sudo to run docker commands.
func needSudo() bool {
	cmd := exec.Command("groups")
	output, err := cmd.Output()
	if err != nil {
		return true
	}
	return !strings.Contains(string(output), "docker")
}

// runDocker executes a docker command, using sudo if necessary.
func runDocker(args ...string) *exec.Cmd {
	if needSudo() {
		return exec.Command("sudo", append([]string{"docker"}, args...)...)
	}
	return exec.Command("docker", args...)
}

// printSuccess prints a success message in green color.
func printSuccess(message string) {
	fmt.Printf("\033[92msuccess  |\033[0m %s\n", message)
}

// printInfo prints an informational message in blue color.
func printInfo(message string) {
	fmt.Printf("\033[94minfo     |\033[0m %s\n", message)
}

// printError prints an error message in red color to stderr.
func printError(message string) {
	fmt.Fprintf(os.Stderr, "\033[91merror    |\033[0m %s\n", message)
}

// checkCompiler verifies that the specified compiler Docker image exists.
func checkCompiler(compiler string) string {
	cmd := runDocker("image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	output, err := cmd.Output()
	if err != nil {
		printError(fmt.Sprintf("Failed to list Docker images: %v", err))
		os.Exit(1)
	}

	expectedImage := fmt.Sprintf("kernel-build-container:%s", compiler)
	if strings.Contains(string(output), expectedImage) {
		printSuccess(fmt.Sprintf("Compiler %s is available", compiler))
		return compiler
	}

	printError(fmt.Sprintf("Compiler %s does not exist.", compiler))
	os.Exit(1)
	return ""
}

// cleanupOldContainer stops and removes any existing container tracked by container.id file.
func cleanupOldContainer(outDir string) {
	cidFile := filepath.Join(outDir, "container.id")
	if _, err := os.Stat(cidFile); err != nil {
		return
	}

	printInfo("Found existing container.id file, cleaning it up...")
	data, err := os.ReadFile(cidFile)
	if err != nil {
		os.Remove(cidFile)
		return
	}

	oldCID := strings.TrimSpace(string(data))
	if oldCID != "" {
		// Check if container is still running
		cmd := runDocker("ps", "-q", "--filter", fmt.Sprintf("id=%s", oldCID))
		output, _ := cmd.Output()
		if len(strings.TrimSpace(string(output))) > 0 {
			printInfo(fmt.Sprintf("Stopping old container %s...", oldCID[:12]))
			stopCmd := runDocker("stop", oldCID)
			stopCmd.Run()
		}
	}
	os.Remove(cidFile)
	printInfo("Cleanup complete")
}

// stopRunningContainers stops any previously running container tracked by /tmp/container.id.
func stopRunningContainers() {
	containerIDFile := "/tmp/container.id"
	if _, err := os.Stat(containerIDFile); err == nil {
		data, err := os.ReadFile(containerIDFile)
		if err == nil {
			containerID := strings.TrimSpace(string(data))
			cmd := runDocker("stop", containerID)
			cmd.Run()
			os.Remove(containerIDFile)
			printInfo("Stopped previously running container")
		}
	}
}

// startContainer starts a Docker container for kernel building.
func startContainer(compiler, srcPath, outPath string) string {
	// Convert paths to absolute (required for Docker volume mounts)
	srcPathAbs, err := filepath.Abs(srcPath)
	if err != nil {
		printError(fmt.Sprintf("Failed to resolve source path: %v", err))
		os.Exit(1)
	}

	outPathAbs, err := filepath.Abs(outPath)
	if err != nil {
		printError(fmt.Sprintf("Failed to resolve output path: %v", err))
		os.Exit(1)
	}

	// Get current username
	currentUser, err := user.Current()
	if err != nil {
		printError(fmt.Sprintf("Failed to get current user: %v", err))
		os.Exit(1)
	}
	username := currentUser.Username

	// Clean up any existing container
	cleanupOldContainer(outPathAbs)

	printInfo(fmt.Sprintf("Starting \"kernel-build-container:%s\"", compiler))
	printInfo(fmt.Sprintf("Source directory \"%s\" mounted at \"~/src\"", srcPathAbs))
	printInfo(fmt.Sprintf("Output directory \"%s\" mounted at \"~/out\"", outPathAbs))

	// Build docker run arguments
	// Z flag for SELinux label
	srcMount := fmt.Sprintf("%s:/home/%s/src:Z", srcPathAbs, username)
	outMount := fmt.Sprintf("%s:/home/%s/out:Z", outPathAbs, username)
	workDir := fmt.Sprintf("/home/%s/src", username)
	imageName := fmt.Sprintf("kernel-build-container:%s", compiler)

	cmd := runDocker("run", "-d",
		"-v", srcMount,
		"-v", outMount,
		"-e", "ARCH=x86_64",
		"-e", "CROSS_COMPILE=x86_64-linux-gnu-",
		"-w", workDir,
		imageName,
		"sleep", "infinity",
	)

	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			printError(fmt.Sprintf("Failed to start container: %s", string(exitErr.Stderr)))
		} else {
			printError(fmt.Sprintf("Failed to start container: %v", err))
		}
		os.Exit(1)
	}

	containerID := strings.TrimSpace(string(output))
	printSuccess(fmt.Sprintf("Started container with ID: %s", containerID[:12]))
	return containerID
}

// expandPath expands ~ to the user's home directory.
func expandPath(path string) string {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, path[1:])
		}
	}
	return path
}

// getUsername returns the current user's username.
func getUsername() string {
	currentUser, err := user.Current()
	if err != nil {
		printError(fmt.Sprintf("Failed to get username: %v", err))
		os.Exit(1)
	}
	return currentUser.Username
}

// dockerExec executes a command inside the Docker container.
func dockerExec(containerID, command string) int {
	cmd := runDocker("exec", "-it", containerID, "bash", "-c", command)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		return 1
	}
	return 0
}

// dockerCp copies a file into the Docker container.
func dockerCp(src, containerID, dst string) error {
	cmd := runDocker("cp", src, fmt.Sprintf("%s:%s", containerID, dst))
	return cmd.Run()
}

// dockerStop stops a Docker container.
func dockerStop(containerID string) {
	cmd := runDocker("stop", containerID)
	cmd.Run()
}

// generateConfigFragment creates a Kconfig fragment string from the given options.
func generateConfigFragment(
	kconfigOptions map[string]struct{},
	kconfigDisable map[string]struct{},
	kconfigSet map[string]struct{},
) string {
	var lines []string

	// Enable specified options (CONFIG_FOO=y)
	for option := range kconfigOptions {
		lines = append(lines, fmt.Sprintf("%s=y", option))
	}

	// Disable specified options (# CONFIG_FOO is not set)
	for option := range kconfigDisable {
		lines = append(lines, fmt.Sprintf("# %s is not set", option))
	}

	// Set options to custom values (CONFIG_FOO=value or CONFIG_FOO="string")
	for option := range kconfigSet {
		if strings.Contains(option, "=") {
			lines = append(lines, option)
		}
	}

	return strings.Join(lines, "\n")
}

// buildKernel builds the Linux kernel inside a Docker container.
func buildKernel(
	containerID string,
	kconfigOptions map[string]struct{},
	kconfigDisable map[string]struct{},
	kconfigSet map[string]struct{},
	noInline bool,
	configFile string,
	makeClean bool,
	isArm64 bool,
) {
	printInfo("Starting kernel build process")

	user := getUsername()
	// Set architecture flags for cross-compilation if building for ARM64
	archFlags := ""
	archEnv := ""
	defconfigPath := "arch/x86/configs/x86_64_defconfig"
	if isArm64 {
		archFlags = "ARCH=arm64 CROSS_COMPILE=aarch64-linux-gnu-"
		archEnv = "ARCH=arm64"
		defconfigPath = "arch/arm64/configs/defconfig"
	}

	// Clean the build directory if requested
	if makeClean {
		printInfo("Executing make mrproper")
		dockerExec(containerID, fmt.Sprintf("cd /home/%s/src && %s make mrproper", user, archFlags))
	}

	// Configure the kernel using merge_config.sh to properly resolve dependencies
	hasKconfigOptions := len(kconfigOptions) > 0 || len(kconfigDisable) > 0 || len(kconfigSet) > 0

	if hasKconfigOptions {
		// Generate config fragment
		fragment := generateConfigFragment(kconfigOptions, kconfigDisable, kconfigSet)
		fragmentPath := fmt.Sprintf("/home/%s/src/fragment.config", user)

		// Write fragment to container
		printInfo("Creating Kconfig fragment file")
		printInfo(fmt.Sprintf("Fragment contents:\n%s", fragment))
		dockerExec(containerID, fmt.Sprintf("cat > %s << 'EOF'\n%s\nEOF", fragmentPath, fragment))

		// Use merge_config.sh to merge base config with fragment
		var baseConfig string
		if configFile != "" {
			configFilePath, _ := filepath.Abs(configFile)
			printInfo(fmt.Sprintf("Using provided config file: %s", configFilePath))
			baseConfigPath := fmt.Sprintf("/home/%s/src/base.config", user)
			dockerCp(configFilePath, containerID, baseConfigPath)
			baseConfig = baseConfigPath
		} else {
			baseConfig = defconfigPath
		}

		printInfo("Running merge_config.sh to merge configs and resolve dependencies")
		mergeCmd := fmt.Sprintf("cd /home/%s/src && %s ./scripts/kconfig/merge_config.sh %s %s",
			user, archEnv, baseConfig, fragmentPath)
		dockerExec(containerID, mergeCmd)

		// Clean up temporary files
		dockerExec(containerID, fmt.Sprintf("rm -f %s", fragmentPath))
		if configFile != "" {
			dockerExec(containerID, fmt.Sprintf("rm -f /home/%s/src/base.config", user))
		}
	} else {
		// No custom options, just use defconfig or provided config
		if configFile != "" {
			configFilePath, _ := filepath.Abs(configFile)
			printInfo(fmt.Sprintf("Using provided config file: %s", configFilePath))
			dockerCp(configFilePath, containerID, fmt.Sprintf("/home/%s/src/.config", user))
			printInfo("Running make olddefconfig")
			dockerExec(containerID, fmt.Sprintf("cd /home/%s/src && %s make olddefconfig", user, archFlags))
		} else {
			printInfo("Executing make defconfig")
			dockerExec(containerID, fmt.Sprintf("cd /home/%s/src && %s make defconfig", user, archFlags))
		}
	}


	// Compile the kernel
	printInfo("Starting kernel compilation")

	// Suppress false positive warnings treated as errors in newer GCC versions (11+/12+)
	// - tools/objtool uses -Werror and triggers -Wuse-after-free false positives
	// - Older kernels trigger -Warray-parameter and -Wstringop-overread warnings
	// HOSTCFLAGS: for host scripts (scripts/*)
	// EXTRA_CFLAGS: for tools/objtool which uses -Werror
	werrorFix := `HOSTCFLAGS="-Wno-error" EXTRA_CFLAGS="-Wno-error"`

	// KCFLAGS: suppress new GCC warnings that older kernels trigger
	// These are valid code patterns that newer GCC versions warn about
	// Also add -fno-allow-store-data-races to work around objtool issues with newer binutils
	kcflagsBase := "-Wno-array-parameter -Wno-stringop-overread -Wno-error"

	// SKIP_STACK_VALIDATION: fix "objtool: missing symbol table" error with newer binutils (2.36+)
	// Newer gas doesn't generate symbol tables for some assembly files by default.
	// Kconfig dependency resolution keeps re-enabling STACK_VALIDATION, so we bypass it
	// at the Makefile level using SKIP_STACK_VALIDATION=1.
	skipObjtool := "SKIP_STACK_VALIDATION=1"
	kflags := ""
	if noInline {
		kflags = fmt.Sprintf(`KCFLAGS="%s -fno-inline-functions -fno-inline-small-functions -fno-inline-functions-called-once"`, kcflagsBase)
	} else {
		kflags = fmt.Sprintf(`KCFLAGS="%s"`, kcflagsBase)
	}
	buildCommand := fmt.Sprintf("cd /home/%s/src && %s make -j$(nproc) %s %s %s", user, archFlags, werrorFix, kflags, skipObjtool)
	result := dockerExec(containerID, buildCommand)

	if result == 0 {
		printSuccess("Kernel compilation completed successfully")
	} else {
		printError(fmt.Sprintf("Kernel compilation failed (exit code: %d)", result))
		printInfo("Tip: If error is not visible, re-run the build in the container manually:")
		printInfo(fmt.Sprintf("  docker exec -it %s bash", containerID[:12]))
		printInfo(fmt.Sprintf("  cd /home/%s/src && %s make -j1 %s %s %s", user, archFlags, werrorFix, kflags, skipObjtool))
		os.Exit(1)
	}
}

// copyFiles copies multiple files to a destination directory.
func copyFiles(sources []string, dest string) error {
	for _, src := range sources {
		srcFile, err := os.Open(src)
		if err != nil {
			return err
		}

		dstPath := filepath.Join(dest, filepath.Base(src))
		dstFile, err := os.Create(dstPath)
		if err != nil {
			srcFile.Close()
			return err
		}

		// Get file info for size
		info, err := srcFile.Stat()
		if err != nil {
			srcFile.Close()
			dstFile.Close()
			return err
		}

		// Copy in chunks
		buf := make([]byte, 1024*1024) // 1MB buffer
		var written int64
		for written < info.Size() {
			n, err := srcFile.Read(buf)
			if n > 0 {
				_, werr := dstFile.Write(buf[:n])
				if werr != nil {
					srcFile.Close()
					dstFile.Close()
					return werr
				}
				written += int64(n)
			}
			if err != nil {
				break
			}
		}

		srcFile.Close()
		dstFile.Close()
	}
	return nil
}

var configNamePattern = regexp.MustCompile(`^CONFIG_[A-Z0-9_]+$`)

func parseConfigList(content string) ([]string, bool) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, false
	}

	parts := strings.Split(trimmed, ",")
	configs := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" || !configNamePattern.MatchString(name) {
			return nil, false
		}
		configs = append(configs, name)
	}

	return configs, true
}

func loadConfigListFile(path string) ([]string, bool, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, false
		}
		printError(fmt.Sprintf("Failed to read %s: %v", path, err))
		return nil, true, false
	}

	configs, ok := parseConfigList(string(data))
	return configs, true, ok
}

func main() {
	// Define flags
	var (
		kasan      bool
		ftrace     bool
		enable     string
		disable    string
		setValue   string
		strip      bool
		noInline   bool
		configFile string
		noClean    bool
		arm64      bool
	)

	flag.BoolVar(&kasan, "kasan", false, "Enable KASAN (Kernel Address Sanitizer)")
	flag.BoolVar(&ftrace, "ftrace", false, "Enable ftrace related Kconfig options")
	flag.StringVar(&enable, "enable", "", "Add given configs to Kconfig options (comma-separated)")
	flag.StringVar(&disable, "disable", "", "Disable given configs in Kconfig options (comma-separated)")
	flag.StringVar(&setValue, "set", "", "Set given configs to specified values (comma-separated)")
	flag.BoolVar(&strip, "strip", false, "Remove CONFIG_DEBUG_INFO and CONFIG_DEBUG_INFO_DWARF4")
	flag.BoolVar(&noInline, "no-inline", false, "Disable function inlining")
	flag.StringVar(&configFile, "config-file", "", "Path to a .config file to use for compilation")
	flag.BoolVar(&noClean, "no-clean", false, "Skip make mrproper before compilation")
	flag.BoolVar(&arm64, "arm64", false, "Build ARM64 kernel instead of x86_64")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <compiler> <source_path> [destination]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Script to build Linux stable kernel.\n\n")
		fmt.Fprintf(os.Stderr, "Positional arguments:\n")
		fmt.Fprintf(os.Stderr, "  compiler      Compiler to use (e.g., gcc-12, clang-15)\n")
		fmt.Fprintf(os.Stderr, "  source_path   Path to Linux kernel source directory\n")
		fmt.Fprintf(os.Stderr, "  destination   Destination to copy the output files (default: .)\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nConfig files:\n")
		fmt.Fprintf(os.Stderr, "  config/enable.txt   Comma-separated CONFIG_* options to enable (=y)\n")
		fmt.Fprintf(os.Stderr, "  config/disable.txt  Comma-separated CONFIG_* options to disable\n")
		fmt.Fprintf(os.Stderr, "  These files are read from the config/ directory in cwd if present.\n")
	}

	flag.Parse()

	// Parse positional arguments
	args := flag.Args()
	if len(args) < 2 {
		flag.Usage()
		os.Exit(1)
	}

	compiler := args[0]
	sourcePath := expandPath(args[1])
	destination := "."
	if len(args) >= 3 {
		destination = args[2]
	}

	// Convert to absolute paths
	sourcePathAbs, _ := filepath.Abs(sourcePath)
	destinationAbs, _ := filepath.Abs(destination)

	printInfo(fmt.Sprintf("Using Linux source path: %s", sourcePathAbs))
	printInfo(fmt.Sprintf("Output files will be copied to: %s", destinationAbs))
	os.MkdirAll(destinationAbs, 0755)

	// Verify compiler exists
	compiler = checkCompiler(compiler)

	// Start build container
	stopRunningContainers()
	containerID := startContainer(compiler, sourcePath, destination)

	// Build Kconfig options set
	kconfigOptions := make(map[string]struct{})
	defaultOptions := []string{
		"CONFIG_DEBUG_INFO",
		"CONFIG_DEBUG_INFO_DWARF4",
		"CONFIG_CONFIGFS_FS",
		"CONFIG_SECURITYFS",
		"CONFIG_MEMCG",
		"CONFIG_MEMCG_KMEM",
	}
	for _, opt := range defaultOptions {
		kconfigOptions[opt] = struct{}{}
	}

	if kasan {
		kasanOptions := []string{
			"CONFIG_KASAN",
			"CONFIG_KASAN_GENERIC",
			"CONFIG_KASAN_INLINE",
			"CONFIG_STACKTRACE",
		}
		for _, opt := range kasanOptions {
			kconfigOptions[opt] = struct{}{}
		}
	}

	if ftrace {
		ftraceOptions := []string{
			"CONFIG_FTRACE",
			"CONFIG_DYNAMIC_FTRACE",
			"CONFIG_FUNCTION_TRACER",
			"CONFIG_FUNCTION_GRAPH_TRACER",
			"CONFIG_STACK_TRACER",
		}
		for _, opt := range ftraceOptions {
			kconfigOptions[opt] = struct{}{}
		}
	}

	if enable != "" {
		for _, opt := range strings.Split(enable, ",") {
			kconfigOptions[opt] = struct{}{}
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		printError(fmt.Sprintf("Failed to determine working directory: %v", err))
		os.Exit(1)
	}

	enablePath := filepath.Join(cwd, "config", "enable.txt")
	if configs, found, ok := loadConfigListFile(enablePath); found {
		if ok {
			printInfo(fmt.Sprintf("Detected config/enable.txt: adding %d configs", len(configs)))
			for _, opt := range configs {
				kconfigOptions[opt] = struct{}{}
			}
		} else {
			printError("Invalid config/enable.txt format; ignoring")
		}
	} else {
		printInfo("config/enable.txt not found; skipping")
	}

	// Handle strip option
	if strip {
		delete(kconfigOptions, "CONFIG_DEBUG_INFO")
		delete(kconfigOptions, "CONFIG_DEBUG_INFO_DWARF4")
	}

	// Build Kconfig disable set
	kconfigDisable := make(map[string]struct{})
	// Disable ORC unwinder - we use frame pointer unwinder instead (enabled below).
	// Note: SKIP_STACK_VALIDATION=1 in the make command is the primary fix for the
	// "objtool: missing symbol table" error with newer binutils. These Kconfig options
	// serve as a fallback for older kernels that don't have SKIP_STACK_VALIDATION.
	kconfigDisable["CONFIG_UNWINDER_ORC"] = struct{}{}
	if disable != "" {
		for _, opt := range strings.Split(disable, ",") {
			kconfigDisable[opt] = struct{}{}
		}
	}

	disablePath := filepath.Join(cwd, "config", "disable.txt")
	if configs, found, ok := loadConfigListFile(disablePath); found {
		if ok {
			printInfo(fmt.Sprintf("Detected config/disable.txt: adding %d configs", len(configs)))
			for _, opt := range configs {
				kconfigDisable[opt] = struct{}{}
			}
		} else {
			printError("Invalid config/disable.txt format; ignoring")
		}
	} else {
		printInfo("config/disable.txt not found; skipping")
	}

	// Enable frame pointer unwinder as alternative to ORC (which requires objtool)
	kconfigOptions["CONFIG_UNWINDER_FRAME_POINTER"] = struct{}{}
	kconfigOptions["CONFIG_FRAME_POINTER"] = struct{}{}

	// Build Kconfig custom values set
	kconfigSet := make(map[string]struct{})
	if setValue != "" {
		for _, opt := range strings.Split(setValue, ",") {
			kconfigSet[opt] = struct{}{}
		}
	}

	// Build the kernel
	buildKernel(
		containerID,
		kconfigOptions,
		kconfigDisable,
		kconfigSet,
		noInline,
		configFile,
		!noClean,
		arm64,
	)

	// Cleanup: stop the container
	printInfo("Stopping the container")
	dockerStop(containerID)

	// Copy build artifacts to destination
	printInfo("Copying output files to the destination")

	var copyErr error
	vmlinuxSrc := filepath.Join(sourcePathAbs, "vmlinux")

	if arm64 {
		// ARM64 uses Image file
		imageSrc := filepath.Join(sourcePathAbs, "arch/arm64/boot/Image")
		copyErr = copyFiles([]string{vmlinuxSrc, imageSrc}, destinationAbs)
	} else {
		// x86_64 uses bzImage file
		bzimageSrc := filepath.Join(sourcePathAbs, "arch/x86/boot/bzImage")
		copyErr = copyFiles([]string{vmlinuxSrc, bzimageSrc}, destinationAbs)
	}

	if copyErr != nil {
		printError("Failed to copy output files")
		os.Exit(1)
	}

	printSuccess(fmt.Sprintf("Output files successfully copied to %s", destinationAbs))
	printSuccess("Kernel build process completed successfully")
}
