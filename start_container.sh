#!/bin/bash

groups | grep docker > /dev/null 2>&1
NEED_SUDO=$?

if [ $NEED_SUDO -eq 1 ]
then
        echo "Hey, we gonna use sudo for running docker"
        SUDO_CMD="sudo"
else
        echo "Hey, you are in docker group, sudo is not needed"
        SUDO_CMD=""
fi

set -e

# Parse options
DETACHED=0
while getopts "d" opt; do
        case $opt in
                d) DETACHED=1 ;;
                *) ;;
        esac
done
shift $((OPTIND - 1))

if [ $# -ne 3 ]
then
        echo "usage: $0 [-d] compiler src_dir out_dir"
        echo ""
        echo "  -d        - run in detached mode (for scripting)"
        echo "  compiler  - compiler version (e.g., gcc-12, clang-15)"
        echo "  src_dir   - source code directory to mount at ~/src"
        echo "  out_dir   - build output directory to mount at ~/out"
        echo ""
        echo "Without -d: starts an interactive bash session in the container at ~/src"
        echo "With -d: starts container in background and prints container ID"
        exit 1
fi

COMPILER=$1
SRC="$2"
OUT="$3"

# Clean up any existing container.id file
CIDFILE="$OUT/container.id"
if [ -f "$CIDFILE" ]
then
        echo "Found existing container.id file, cleaning it up..."
        OLD_CID=$(cat "$CIDFILE")
        # Try to stop the old container if it's still running
        if $SUDO_CMD docker ps -q --filter "id=$OLD_CID" | grep -q .; then
                echo "Stopping old container $OLD_CID..."
                $SUDO_CMD docker stop "$OLD_CID" > /dev/null 2>&1 || true
        fi
        rm -f "$CIDFILE"
        echo "Cleanup complete"
fi

echo "Starting \"kernel-build-container:$COMPILER\""
echo "Source code directory \"$SRC\" is mounted at \"~/src\""
echo "Build output directory \"$OUT\" is mounted at \"~/out\""
echo ""

# Z for setting SELinux label
if [ $DETACHED -eq 1 ]; then
        # Detached mode: start container in background for scripting
        CONTAINER_ID=$($SUDO_CMD docker run -d \
          -v "$SRC:/home/$(id -nu)/src:Z" \
          -v "$OUT:/home/$(id -nu)/out:Z" \
          -e ARCH=x86_64 \
          -e CROSS_COMPILE=x86_64-linux-gnu- \
          -w "/home/$(id -nu)/src" \
          kernel-build-container:$COMPILER \
          sleep infinity)
        echo "$CONTAINER_ID"
else
        # Interactive mode: start bash session
        $SUDO_CMD docker run -it --rm \
          -v "$SRC:/home/$(id -nu)/src:Z" \
          -v "$OUT:/home/$(id -nu)/out:Z" \
          -e ARCH=x86_64 \
          -e CROSS_COMPILE=x86_64-linux-gnu- \
          -w "/home/$(id -nu)/src" \
          kernel-build-container:$COMPILER \
          bash
fi
