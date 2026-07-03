package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"kernel-build-containers/src/kernelbuild"

	flag "github.com/spf13/pflag"
)

var dockerRunner kernelbuild.DockerRunner

// runDocker executes a docker command using the detected Docker runner.
func runDocker(args ...string) *exec.Cmd {
	return dockerRunner.Command(args...)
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

func shortContainerID(containerID string) string {
	if len(containerID) <= 12 {
		return containerID
	}
	return containerID[:12]
}

// startContainer starts a Docker container for kernel building.
func startContainer(compiler, srcPath, outPath string) (string, error) {
	// Convert paths to absolute (required for Docker volume mounts)
	srcPathAbs, err := filepath.Abs(srcPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve source path: %w", err)
	}

	outPathAbs, err := filepath.Abs(outPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve output path: %w", err)
	}

	// Get current username
	currentUser, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("failed to get current user: %w", err)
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

	runArgs := []string{
		"run", "-d",
		"-v", srcMount,
		"-v", outMount,
	}
	runArgs = append(runArgs, dockerRunner.ContainerRunArgs(username)...)
	runArgs = append(runArgs,
		"-w", workDir,
		imageName,
		"sleep", "infinity",
	)

	cmd := runDocker(runArgs...)
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("failed to start container: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("failed to start container: %w", err)
	}

	containerID := strings.TrimSpace(string(output))
	printSuccess(fmt.Sprintf("Started container with ID: %s", shortContainerID(containerID)))
	if err := verifyWritableMounts(containerID, username); err != nil {
		dockerStop(containerID)
		return "", err
	}
	return containerID, nil
}

func verifyWritableMounts(containerID, username string) error {
	srcTest := fmt.Sprintf("/home/%s/src/.kernel-build-write-test", username)
	outTest := fmt.Sprintf("/home/%s/out/.kernel-build-write-test", username)
	command := fmt.Sprintf("touch %s %s && rm -f %s %s", srcTest, outTest, srcTest, outTest)
	if _, err := dockerExecOutput(containerID, command); err != nil {
		return fmt.Errorf("container cannot write to mounted source/output directories: %w", err)
	}
	printSuccess("Mounted source and output directories are writable")
	return nil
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
	cmd := runDocker("exec", "-i", containerID, "bash", "-c", command)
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

// dockerExecOutput executes a command inside the Docker container and returns stdout.
func dockerExecOutput(containerID, command string) (string, error) {
	cmd := runDocker("exec", containerID, "bash", "-c", command)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// detectContainerArch returns the architecture of the running build container.
func detectContainerArch(containerID string) (string, error) {
	output, err := dockerExecOutput(containerID, "dpkg --print-architecture")
	if err != nil {
		return "", fmt.Errorf("failed to detect container architecture: %w", err)
	}

	containerArch := kernelbuild.NormalizeHostArch(output)
	if containerArch != "amd64" && containerArch != "arm64" {
		return "", fmt.Errorf("unsupported container architecture: %s (supported: amd64, arm64)", output)
	}

	printInfo(fmt.Sprintf("Container architecture: %s", containerArch))
	return containerArch, nil
}

// validateBuildToolchain fails early if the required compiler prefix is missing.
func validateBuildToolchain(containerID string, arch kernelbuild.ArchConfig) error {
	compiler := "gcc"
	if arch.CrossCompile != "" {
		compiler = arch.CrossCompile + "gcc"
	}

	path, err := dockerExecOutput(containerID, fmt.Sprintf("command -v %s", compiler))
	if err != nil {
		return fmt.Errorf("required compiler %q is not available in the container", compiler)
	}
	printInfo(fmt.Sprintf("Using compiler %s (%s)", compiler, path))
	return nil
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

func dockerExecStep(containerID, description, command string) error {
	if result := dockerExec(containerID, command); result != 0 {
		return fmt.Errorf("%s failed (exit code: %d)", description, result)
	}
	return nil
}

// generateConfigFragment creates a Kconfig fragment string from the given options.
func generateConfigFragment(
	kconfigOptions map[string]struct{},
	kconfigDisable map[string]struct{},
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

	return strings.Join(lines, "\n")
}

// buildKernel builds the Linux kernel inside a Docker container.
func buildKernel(
	containerID string,
	kconfigOptions map[string]struct{},
	kconfigDisable map[string]struct{},
	configFile string,
	makeClean bool,
	target string,
	containerArch string,
) error {
	printInfo("Starting kernel build process")

	user := getUsername()
	// Set architecture flags based on container and target architecture.
	arch := kernelbuild.ResolveArchConfig(containerArch, target)
	if err := validateBuildToolchain(containerID, arch); err != nil {
		return err
	}

	archFlags := ""
	if arch.CrossCompile != "" {
		archFlags = fmt.Sprintf("ARCH=%s CROSS_COMPILE=%s", arch.KernelArch, arch.CrossCompile)
	} else {
		archFlags = fmt.Sprintf("ARCH=%s", arch.KernelArch)
	}
	archEnv := fmt.Sprintf("ARCH=%s", arch.KernelArch)
	defconfigPath := arch.Defconfig

	// Clean the build directory if requested
	if makeClean {
		printInfo("Executing make mrproper")
		if err := dockerExecStep(containerID, "make mrproper",
			fmt.Sprintf("cd /home/%s/src && %s make mrproper", user, archFlags)); err != nil {
			return err
		}

		// Clean stale objtool/tools binaries that may have been built on the host
		// or in a container with a different glibc version. make mrproper doesn't
		// clean tools/objtool/ (it has its own build system), and stale binaries
		// cause GLIBC version mismatch errors when the container's glibc is older.
		printInfo("Cleaning stale tools/objtool build artifacts")
		if err := dockerExecStep(containerID, "cleaning stale tools/objtool build artifacts",
			fmt.Sprintf("cd /home/%s/src && find tools/ -name '*.o' -o -name '.*.cmd' -o -name '.*.d' -o -name 'fixdep' -o -name 'objtool' | xargs rm -f 2>/dev/null; true",
				user)); err != nil {
			return err
		}

		// Configure the kernel using merge_config.sh to properly resolve dependencies
		hasKconfigOptions := len(kconfigOptions) > 0 || len(kconfigDisable) > 0

		if hasKconfigOptions {
			// Generate config fragment
			fragment := generateConfigFragment(kconfigOptions, kconfigDisable)
			fragmentPath := fmt.Sprintf("/home/%s/src/fragment.config", user)

			// Write fragment to container
			printInfo("Creating Kconfig fragment file")
			printInfo(fmt.Sprintf("Fragment contents:\n%s", fragment))
			if err := dockerExecStep(containerID, "creating Kconfig fragment file",
				fmt.Sprintf("cat > %s << 'EOF'\n%s\nEOF", fragmentPath, fragment)); err != nil {
				return err
			}

			// Use merge_config.sh to merge base config with fragment
			var baseConfig string
			if configFile != "" {
				configFilePath, _ := filepath.Abs(configFile)
				printInfo(fmt.Sprintf("Using provided config file: %s", configFilePath))
				baseConfigPath := fmt.Sprintf("/home/%s/src/base.config", user)
				if err := dockerCp(configFilePath, containerID, baseConfigPath); err != nil {
					return fmt.Errorf("copying provided config file into container failed: %w", err)
				}
				baseConfig = baseConfigPath
			} else {
				baseConfig = defconfigPath
			}

			printInfo("Running merge_config.sh to merge configs and resolve dependencies")
			mergeCmd := fmt.Sprintf("cd /home/%s/src && %s ./scripts/kconfig/merge_config.sh %s %s",
				user, archEnv, baseConfig, fragmentPath)
			if err := dockerExecStep(containerID, "merge_config.sh", mergeCmd); err != nil {
				return err
			}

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
				if err := dockerCp(configFilePath, containerID, fmt.Sprintf("/home/%s/src/.config", user)); err != nil {
					return fmt.Errorf("copying provided config file into container failed: %w", err)
				}
				printInfo("Running make olddefconfig")
				if err := dockerExecStep(containerID, "make olddefconfig",
					fmt.Sprintf("cd /home/%s/src && %s make olddefconfig", user, archFlags)); err != nil {
					return err
				}
			} else {
				printInfo("Executing make defconfig")
				if err := dockerExecStep(containerID, "make defconfig",
					fmt.Sprintf("cd /home/%s/src && %s make defconfig", user, archFlags)); err != nil {
					return err
				}
			}
		}
	} else {
		printInfo("Skipping clean and config steps; previous .config will be used")
	}

	// Ensure .config is complete and consistent before compiling.
	// This silently sets any new/unresolved options to their defaults,
	// preventing interactive prompts during the build.
	printInfo("Running make olddefconfig to finalize .config")
	if err := dockerExecStep(containerID, "make olddefconfig",
		fmt.Sprintf("cd /home/%s/src && %s make olddefconfig", user, archFlags)); err != nil {
		return err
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
	kflags := fmt.Sprintf(`KCFLAGS="%s"`, kcflagsBase)
	buildCommand := fmt.Sprintf("cd /home/%s/src && %s make -j$(nproc) %s %s %s", user, archFlags, werrorFix, kflags, skipObjtool)
	result := dockerExec(containerID, buildCommand)

	if result == 0 {
		printSuccess("Kernel compilation completed successfully")
	} else {
		printError(fmt.Sprintf("Kernel compilation failed (exit code: %d)", result))
		printInfo("Tip: If error is not visible, re-run the build in the container manually:")
		printInfo(fmt.Sprintf("  %s exec -it %s bash", dockerRunner.Description(), shortContainerID(containerID)))
		printInfo(fmt.Sprintf("  cd /home/%s/src && %s make -j1 %s %s %s", user, archFlags, werrorFix, kflags, skipObjtool))
		return fmt.Errorf("kernel compilation failed (exit code: %d)", result)
	}
	return nil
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

var configLinePattern = regexp.MustCompile(`^(CONFIG_[A-Z0-9_]+)=(y|n)$`)

// parseConfigTxt parses a kernel-config-style file where each line is
// CONFIG_FOO=y or CONFIG_FOO=n. Returns enable list, disable list, and ok.
func parseConfigTxt(content string) ([]string, []string, bool) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, nil, false
	}

	var enable, disable []string
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := configLinePattern.FindStringSubmatch(line)
		if m == nil {
			return nil, nil, false
		}
		if m[2] == "y" {
			enable = append(enable, m[1])
		} else {
			disable = append(disable, m[1])
		}
	}

	return enable, disable, true
}

// loadConfigTxtFile reads and parses a config.txt file.
// Returns enable list, disable list, found, ok.
func loadConfigTxtFile(path string) ([]string, []string, bool, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, false, false
		}
		printError(fmt.Sprintf("Failed to read %s: %v", path, err))
		return nil, nil, true, false
	}

	enable, disable, ok := parseConfigTxt(string(data))
	return enable, disable, true, ok
}

func main() {
	// Define flags
	var (
		kasan      bool
		ftrace     bool
		strip      bool
		configFile string
		noClean    bool
		target     string
	)

	flag.BoolVar(&kasan, "kasan", false, "Enable KASAN (Kernel Address Sanitizer)")
	flag.BoolVar(&ftrace, "ftrace", false, "Enable ftrace related Kconfig options")
	flag.BoolVar(&strip, "strip", false, "Remove CONFIG_DEBUG_INFO and CONFIG_DEBUG_INFO_DWARF4")
	flag.StringVar(&configFile, "config-file", "", "Path to a .config file to use for compilation")
	flag.BoolVarP(&noClean, "no-clean", "n", false, "Skip make mrproper before compilation")
	flag.StringVarP(&target, "target", "t", kernelbuild.GoArchToTarget(runtime.GOARCH), "Target architecture: x86_64 or arm64 (default: native)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <compiler> <source_path> [destination]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Script to build Linux stable kernel.\n\n")
		fmt.Fprintf(os.Stderr, "Positional arguments:\n")
		fmt.Fprintf(os.Stderr, "  compiler      Compiler to use (e.g., gcc-12, clang-15)\n")
		fmt.Fprintf(os.Stderr, "  source_path   Path to Linux kernel source directory\n")
		fmt.Fprintf(os.Stderr, "  destination   Destination to copy the output files (default: .)\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nConfig file (read from config/config.txt in cwd if present):\n")
		fmt.Fprintf(os.Stderr, "  Each line is CONFIG_FOO=y to enable or CONFIG_FOO=n to disable.\n")
		fmt.Fprintf(os.Stderr, "  Lines starting with # are comments. Example:\n\n")
		fmt.Fprintf(os.Stderr, "    # Enable userfaultfd for heap exploitation\n")
		fmt.Fprintf(os.Stderr, "    CONFIG_USERFAULTFD=y\n")
		fmt.Fprintf(os.Stderr, "    # Disable KASLR for easier debugging\n")
		fmt.Fprintf(os.Stderr, "    CONFIG_RANDOMIZE_BASE=n\n\n")
		fmt.Fprintf(os.Stderr, "  When used with --config-file, config.txt options override the base config.\n")
	}

	flag.Parse()

	// Validate target architecture
	if target != "x86_64" && target != "arm64" {
		printError(fmt.Sprintf("Unsupported target architecture: %s (supported: x86_64, arm64)", target))
		os.Exit(1)
	}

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

	var err error
	dockerRunner, err = kernelbuild.DetectDockerRunner()
	if err != nil {
		printError(fmt.Sprintf("%v", err))
		os.Exit(1)
	}
	printInfo(fmt.Sprintf("Using Docker via %s (%s)", dockerRunner.Description(), dockerRunner.Mode()))

	// Verify compiler exists
	compiler = checkCompiler(compiler)

	// Start build container
	stopRunningContainers()
	containerID, err := startContainer(compiler, sourcePath, destination)
	if err != nil {
		printError(fmt.Sprintf("%v", err))
		os.Exit(1)
	}
	stopContainer := func() {
		printInfo("Stopping the container")
		dockerStop(containerID)
	}
	failWithContainer := func(message string) {
		printError(message)
		stopContainer()
		os.Exit(1)
	}
	containerArch, err := detectContainerArch(containerID)
	if err != nil {
		failWithContainer(fmt.Sprintf("%v", err))
	}

	// Build Kconfig options set
	kconfigOptions := make(map[string]struct{})
	defaultOptions := []string{
		"CONFIG_DEBUG_INFO",
		"CONFIG_DEBUG_INFO_DWARF4",
		"CONFIG_CONFIGFS_FS",
		"CONFIG_SECURITYFS",
		"CONFIG_MEMCG",
		// Note: CONFIG_MEMCG_KMEM is intentionally omitted — it is a
		// prompt-less bool that is auto-enabled by CONFIG_MEMCG in the
		// Kconfig dependency system. Including it here would be harmless
		// but misleading, since it cannot be independently disabled via
		// config fragments.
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

	cwd, err := os.Getwd()
	if err != nil {
		failWithContainer(fmt.Sprintf("Failed to determine working directory: %v", err))
	}

	// Build Kconfig disable set
	kconfigDisable := make(map[string]struct{})
	// Disable ORC unwinder - we use frame pointer unwinder instead (enabled below).
	// Note: SKIP_STACK_VALIDATION=1 in the make command is the primary fix for the
	// "objtool: missing symbol table" error with newer binutils. These Kconfig options
	// serve as a fallback for older kernels that don't have SKIP_STACK_VALIDATION.
	kconfigDisable["CONFIG_UNWINDER_ORC"] = struct{}{}
	// Disable stack validation to prevent objtool from being built at all.
	// This avoids GLIBC mismatch errors when stale objtool binaries exist in
	// the source tree from a previous build with a different toolchain.
	kconfigDisable["CONFIG_STACK_VALIDATION"] = struct{}{}

	// Load config/config.txt if present
	configTxtPath := filepath.Join(cwd, "config", "config.txt")
	if enable, disable, found, ok := loadConfigTxtFile(configTxtPath); found {
		if ok {
			printInfo(fmt.Sprintf("Detected config/config.txt: %d enable, %d disable", len(enable), len(disable)))

			// Warn user that config.txt will override --config-file
			if configFile != "" {
				fmt.Printf("config/config.txt will override options from --config-file. Continue? [y/n] ")
				scanner := bufio.NewScanner(os.Stdin)
				scanner.Scan()
				answer := strings.TrimSpace(strings.ToLower(scanner.Text()))
				if answer != "y" && answer != "yes" {
					printInfo("Aborted by user")
					stopContainer()
					os.Exit(0)
				}
			}

			for _, opt := range enable {
				kconfigOptions[opt] = struct{}{}
				delete(kconfigDisable, opt)
			}
			// Known Kconfig parent→child relationships among default options.
			// Disabling a child that is auto-enabled by its parent requires
			// also disabling the parent, since Kconfig will silently re-enable
			// prompt-less or select-forced children.
			kconfigParents := map[string]string{
				"CONFIG_MEMCG_KMEM": "CONFIG_MEMCG",
			}

			for _, opt := range disable {
				kconfigDisable[opt] = struct{}{}
				delete(kconfigOptions, opt)
				if parent, ok := kconfigParents[opt]; ok {
					if _, enabled := kconfigOptions[parent]; enabled {
						printInfo(fmt.Sprintf(
							"%s is auto-enabled by %s; disabling %s as well",
							opt, parent, parent))
						kconfigDisable[parent] = struct{}{}
						delete(kconfigOptions, parent)
					}
				}
			}
		} else {
			failWithContainer("Invalid config/config.txt format (expected CONFIG_FOO=y or CONFIG_FOO=n per line)")
		}
	}

	// Handle strip option
	if strip {
		delete(kconfigOptions, "CONFIG_DEBUG_INFO")
		delete(kconfigOptions, "CONFIG_DEBUG_INFO_DWARF4")
	}

	// Enable frame pointer unwinder as alternative to ORC (which requires objtool)
	kconfigOptions["CONFIG_UNWINDER_FRAME_POINTER"] = struct{}{}
	kconfigOptions["CONFIG_FRAME_POINTER"] = struct{}{}

	// Build the kernel
	if err := buildKernel(
		containerID,
		kconfigOptions,
		kconfigDisable,
		configFile,
		!noClean,
		target,
		containerArch,
	); err != nil {
		failWithContainer(fmt.Sprintf("%v", err))
	}

	// Cleanup: stop the container
	stopContainer()

	// Copy build artifacts to destination
	printInfo("Copying output files to the destination")

	var copyErr error
	vmlinuxSrc := filepath.Join(sourcePathAbs, "vmlinux")
	arch := kernelbuild.ResolveArchConfig(containerArch, target)
	imageSrc := filepath.Join(sourcePathAbs, arch.ImagePath)
	copyErr = copyFiles([]string{vmlinuxSrc, imageSrc}, destinationAbs)

	if copyErr != nil {
		printError("Failed to copy output files")
		os.Exit(1)
	}

	printSuccess(fmt.Sprintf("Output files successfully copied to %s", destinationAbs))
	printSuccess("Kernel build process completed successfully")
}
