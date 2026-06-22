# Kernel Build Containers

Small Docker-based helper for building Linux kernels with pinned GCC/Clang
toolchains. Images are built for the Docker host architecture and include cross
toolchains for the other supported 64-bit target.

## Build a Compiler Image

```sh
make
./build_container gcc-11
./build_container gcc-4.9,gcc-11
```

Pass one compiler, or a comma-separated compiler list with no spaces.

## Build a Kernel

```sh
make
./build_kernel --target x86_64 gcc-11 /path/to/linux /path/to/out
./build_kernel -t arm64 gcc-11 /path/to/linux /path/to/out
```

The output directory receives `vmlinux` plus the architecture image:
`arch/x86/boot/bzImage` for x86_64 or `arch/arm64/boot/Image` for arm64.

Supported host/target pairs are:

- x86_64 on x86_64
- arm64 on x86_64
- arm64 on arm64
- x86_64 on arm64

## Manual Container

```sh
./run_build_container gcc-11 -t arm64 /path/to/linux /path/to/out
```

Inside the container, `ARCH` and `CROSS_COMPILE` are set for the selected
target.

Rootless Docker is detected automatically. On rootless Docker, containers run
with the permissions needed to write the mounted source and output directories.

Use `make install` to install `build_kernel`, `build_container`, and
`run_build_container` to `~/.local/bin`. Override `PREFIX` if you want a
different install root.

## Acknowledgements

Inspired by
[a13xp0p0v/kernel-build-containers](https://github.com/a13xp0p0v/kernel-build-containers).
