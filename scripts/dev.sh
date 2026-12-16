#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="${LUGO_DEV_IMAGE:-lugo-dev}"

usage() {
	cat <<'EOF'
Usage: scripts/dev.sh <command>

Commands:
  test    Run go test ./... inside an ephemeral container
  vet     Run go vet ./... inside an ephemeral container
  build   Build the lugo binary inside an ephemeral container
  shell   Open an interactive shell inside the dev container
  image   Build (or rebuild) the dev container image

The container mounts only the repository source at /src; host home and plugin
directories are not mounted.
EOF
}

ensure_image() {
	if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
		docker build -f "$ROOT/Containerfile" -t "$IMAGE" "$ROOT"
	fi
}

# bubblewrap needs --privileged to mount /proc inside a container.
run_container() {
	docker run --rm \
		--privileged \
		-v "$ROOT:/src" \
		-w /src \
		"$IMAGE" "$@"
}

command="${1:-test}"
case "$command" in
	test|vet|build|shell|image) ;;
	-h|--help|help) usage; exit 0 ;;
	*) echo "Unknown command: $command" >&2; usage >&2; exit 2 ;;
esac

case "$command" in
	image)
		docker build -f "$ROOT/Containerfile" -t "$IMAGE" "$ROOT"
		;;
	test)
		ensure_image
		run_container go test ./...
		;;
	vet)
		ensure_image
		run_container go vet ./...
		;;
	build)
		ensure_image
		run_container go build -o /tmp/lugo .
		;;
	shell)
		ensure_image
		docker run --rm -it \
			--privileged \
			-v "$ROOT:/src" \
			-w /src \
			"$IMAGE" bash
		;;
esac
