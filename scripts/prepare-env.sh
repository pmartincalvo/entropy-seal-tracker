#!/usr/bin/env bash
#
# Prepare the local dev environment for entropy-seal-tracker. Targets Debian.
#
# Installs:
#   * Go, pinned to the 1.26 series, into $GO_INSTALL_DIR/go (default /usr/local/go)
#   * just, into $JUST_INSTALL_DIR (default ~/.local/bin)
#   * bats-core runtime files, vendored into ./third_party/bats
#
# Re-running is safe: each step is skipped when it is already at the wanted version.
#
# Environment overrides:
#   GO_VERSION=go1.26.5           pin an exact Go version instead of resolving the latest 1.26.x
#   GO_INSTALL_DIR=$HOME/.local   install Go somewhere writable, to avoid needing sudo
#   JUST_VERSION=1.58.0           pin just
#   JUST_INSTALL_DIR=~/.local/bin where the just binary lands
#   BATS_CORE_VERSION=v1.14.0     pin bats-core

set -euo pipefail

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

GO_SERIES=1.26
GO_VERSION_FALLBACK=go1.26.5
GO_PLATFORM=linux-amd64
GO_INSTALL_DIR=${GO_INSTALL_DIR:-/usr/local}

BATS_CORE_VERSION=${BATS_CORE_VERSION:-v1.14.0}

# Not a top-level vendor/, because `go mod vendor` owns that directory and would
# delete anything in it that is not a Go dependency.
BATS_DIR="$REPO_ROOT/third_party/bats"

JUST_VERSION=${JUST_VERSION:-1.58.0}
JUST_PLATFORM=x86_64-unknown-linux-musl
JUST_INSTALL_DIR=${JUST_INSTALL_DIR:-$HOME/.local/bin}

log() { printf '==> %s\n' "$*"; }
info() { printf '    %s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

need_cmd() {
	command -v "$1" >/dev/null 2>&1 || die "required command not found: $1"
}

WORKDIR=$(mktemp -d)
trap 'rm -rf "$WORKDIR"' EXIT

# A directory that does not exist yet is still creatable without root, as long
# as its closest existing ancestor is writable — so walk up before deciding.
needs_root() {
	local dir=$1 parent
	while [[ ! -e $dir ]]; do
		parent=$(dirname "$dir")
		[[ $parent == "$dir" ]] && break
		dir=$parent
	done
	[[ ! -w $dir ]]
}

resolve_go_version() {
	if [[ -n ${GO_VERSION:-} ]]; then
		printf '%s' "$GO_VERSION"
		return
	fi

	local found
	found=$(curl -fsSL --max-time 20 'https://go.dev/dl/?mode=json&include=all' 2>/dev/null |
		grep -o "\"version\": *\"go${GO_SERIES}\.[0-9][0-9.]*\"" |
		head -1 | grep -o 'go[0-9.]*' || true)

	if [[ -z $found ]]; then
		warn "could not resolve the latest Go ${GO_SERIES}.x from go.dev; using ${GO_VERSION_FALLBACK}"
		found=$GO_VERSION_FALLBACK
	fi
	printf '%s' "$found"
}

fetch() {
	local url=$1 dest=$2
	local curl_opts=(-fL --progress-bar)
	[[ -t 2 ]] || curl_opts=(-fL -sS) # no progress meter when piped to a log
	curl "${curl_opts[@]}" -o "$dest" "$url" || die "failed to download $url"
}

verify_sha256() {
	local file=$1 want=$2 have
	have=$(sha256sum "$file" | awk '{print $1}')
	[[ $have == "$want" ]] ||
		die "checksum mismatch for $(basename "$file")"$'\n'"  expected $want"$'\n'"  got      $have"
	info "checksum ok"
}

warn_if_not_on_path() {
	case ":$PATH:" in
	*":$1:"*) ;;
	*) warn "$1 is not on your PATH; add: export PATH=\"$1:\$PATH\"" ;;
	esac
}

install_go() {
	local want target_root
	want=$(resolve_go_version)
	target_root="$GO_INSTALL_DIR/go"

	if [[ -x "$target_root/bin/go" ]]; then
		local have
		have=$("$target_root/bin/go" version | awk '{print $3}')
		if [[ $have == "$want" ]]; then
			log "Go $want already installed at $target_root"
			return
		fi
		info "found $have at $target_root, replacing it with $want"
	fi

	local tarball url want_sha sudo=''
	tarball="${want}.${GO_PLATFORM}.tar.gz"
	url="https://go.dev/dl/${tarball}"

	log "Installing Go $want ($GO_PLATFORM)"
	info "downloading $url"
	fetch "$url" "$WORKDIR/$tarball"

	want_sha=$(curl -fsSL "https://dl.google.com/go/${tarball}.sha256") ||
		die "failed to fetch the checksum for $tarball"
	verify_sha256 "$WORKDIR/$tarball" "$want_sha"

	# Guard the rm below: only ever remove a path we constructed as .../go.
	[[ $target_root == */go ]] || die "refusing to remove $target_root"

	if needs_root "$GO_INSTALL_DIR"; then
		command -v sudo >/dev/null 2>&1 ||
			die "$GO_INSTALL_DIR is not writable and sudo is unavailable; set GO_INSTALL_DIR to a path you own"
		sudo=sudo
		info "$GO_INSTALL_DIR needs root — sudo may ask for your password"
	fi

	info "unpacking into $target_root"
	$sudo rm -rf "$target_root"
	$sudo mkdir -p "$GO_INSTALL_DIR"
	$sudo tar -C "$GO_INSTALL_DIR" -xzf "$WORKDIR/$tarball"

	log "Go $("$target_root/bin/go" version | awk '{print $3}') installed"
	warn_if_not_on_path "$target_root/bin"
}

# just ships prebuilt static binaries plus a SHA256SUMS asset per release, so
# this one gets a properly verified checksum. The tarball also carries a man
# page, completions and docs; we keep only the binary.
install_just() {
	if [[ -x "$JUST_INSTALL_DIR/just" ]]; then
		local have
		have=$("$JUST_INSTALL_DIR/just" --version | awk '{print $2}')
		if [[ $have == "$JUST_VERSION" ]]; then
			log "just $JUST_VERSION already installed at $JUST_INSTALL_DIR/just"
			return
		fi
		info "found just $have, replacing it with $JUST_VERSION"
	fi

	local tarball base want_sha
	tarball="just-${JUST_VERSION}-${JUST_PLATFORM}.tar.gz"
	base="https://github.com/casey/just/releases/download/${JUST_VERSION}"

	log "Installing just $JUST_VERSION ($JUST_PLATFORM)"
	info "downloading $base/$tarball"
	fetch "$base/$tarball" "$WORKDIR/$tarball"

	want_sha=$(curl -fsSL "$base/SHA256SUMS" | awk -v f="$tarball" '$2 == f {print $1}')
	[[ -n $want_sha ]] || die "no checksum for $tarball in $base/SHA256SUMS"
	verify_sha256 "$WORKDIR/$tarball" "$want_sha"

	mkdir -p "$JUST_INSTALL_DIR"
	tar -C "$WORKDIR" -xzf "$WORKDIR/$tarball" just
	install -m 755 "$WORKDIR/just" "$JUST_INSTALL_DIR/just"

	log "just $("$JUST_INSTALL_DIR/just" --version | awk '{print $2}') installed"
	warn_if_not_on_path "$JUST_INSTALL_DIR"
}

# bats is not a single binary: bin/bats is a bash wrapper that sources ~20 files
# under libexec/bats-core and lib/bats-core. So we clone to a temp dir, let the
# project's own install.sh lay down just those runtime pieces, and drop the rest
# of the repo (.git, docs, Dockerfiles, its own test suite) on the floor.
install_bats() {
	local want=${BATS_CORE_VERSION#v}

	if [[ -x "$BATS_DIR/bin/bats" ]]; then
		local have
		have=$("$BATS_DIR/bin/bats" --version | awk '{print $2}')
		if [[ $have == "$want" ]]; then
			log "bats-core $BATS_CORE_VERSION already vendored"
			return
		fi
		info "bats-core: $have -> $want"
		rm -rf "$BATS_DIR"
	fi

	local src="$WORKDIR/bats-core"
	log "Installing bats-core $BATS_CORE_VERSION"
	git -c advice.detachedHead=false clone --quiet --depth 1 \
		--branch "$BATS_CORE_VERSION" \
		https://github.com/bats-core/bats-core.git "$src" ||
		die "failed to clone bats-core at $BATS_CORE_VERSION"

	mkdir -p "$BATS_DIR"
	"$src/install.sh" "$BATS_DIR" >/dev/null ||
		die "bats-core install.sh failed"

	log "bats-core $BATS_CORE_VERSION -> ${BATS_DIR#"$REPO_ROOT"/}"
}

main() {
	need_cmd curl
	need_cmd git
	need_cmd tar
	need_cmd awk
	need_cmd sha256sum

	[[ ${SKIP_GO:-0} == 1 ]] && log "skipping Go (SKIP_GO=1)" || install_go
	[[ ${SKIP_JUST:-0} == 1 ]] && log "skipping just (SKIP_JUST=1)" || install_just
	[[ ${SKIP_BATS:-0} == 1 ]] && log "skipping bats (SKIP_BATS=1)" || install_bats

	echo
	log "Environment ready"
	if [[ ${SKIP_GO:-0} != 1 ]]; then
		info "go   $("$GO_INSTALL_DIR/go/bin/go" version | awk '{print $3, $4}')"
	fi
	if [[ ${SKIP_JUST:-0} != 1 ]]; then
		info "just $("$JUST_INSTALL_DIR/just" --version | awk '{print $2}')"
	fi
	if [[ ${SKIP_BATS:-0} != 1 ]]; then
		info "bats $("$BATS_DIR/bin/bats" --version | awk '{print $2}')"
		info "run the black-box tests with: ./third_party/bats/bin/bats test/"
	fi
}

main "$@"
