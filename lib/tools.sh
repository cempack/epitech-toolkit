# shellcheck shell=bash
# The epitech binary: downloaded from the latest toolkit-v0.N release and
# checked against its SHA256SUMS. install.sh uses install_epitech_binary.
#
# It is also the bridge for installs from before the binary: their weekly
# epitech-upgrade is a bash script that downloads this repository and calls
# upgrade_dump_tools (directly, or through lib/neovim.sh for the oldest). That
# installs the binary and runs `epitech install --no-upgrade`, which points the
# timer at `epitech upgrade` and removes the old epitech-* commands: from the
# next week on, only the binary runs.

# The packages install.sh adds that aren't installed, space-separated. The
# lists live in lib/system.sh, next to this file in the checkout.
missing_packages() {
    local package missing=""
    [ -f "${1}/lib/system.sh" ] || return 0
    # shellcheck source=lib/system.sh
    . "${1}/lib/system.sh" || return 0
    case "$(dump_os)" in arch | ubuntu) ;; *) return 0 ;; esac
    while IFS= read -r package; do
        package_installed "$package" || missing="${missing}${package} "
    done < <(dump_packages)
    printf '%s' "${missing% }"
}

# Where the release lives; tests point it at a directory of their own.
toolkit_release_url() {
    printf '%s' "${EPITECH_TOOLKIT_RELEASE_URL:-https://github.com/cempack/epitech-toolkit/releases/latest/download}"
}

toolkit_arch() {
    case "$(uname -m)" in
        x86_64 | amd64) printf amd64 ;;
        aarch64 | arm64) printf arm64 ;;
        *) return 1 ;;
    esac
}

toolkit_fetch() {
    local url="$1" out="$2"
    case "$url" in
        file://*) cp "${url#file://}" "$out" 2>/dev/null ;;
        *) curl -fsSL --retry 3 --connect-timeout 15 --max-time 300 -o "$out" "$url" 2>/dev/null ;;
    esac
}

# Installs ~/.local/bin/epitech. Prints what it did; returns 1, changing
# nothing, when the binary can't be downloaded, checked or run.
install_epitech_binary() {
    local check_only="${1:-0}" force="${2:-0}"
    local bin_dir="${PREFIX:-${HOME}/.local}/bin" arch asset base tmp sum want got installed
    arch=$(toolkit_arch) || { warn "no epitech binary for $(uname -m)"; return 1; }
    asset="epitech-linux-${arch}"
    base=$(toolkit_release_url)
    tmp=$(mktemp -d) || return 1
    if ! toolkit_fetch "${base}/SHA256SUMS" "${tmp}/SHA256SUMS"; then
        rm -rf "$tmp"; warn "could not download the epitech release's SHA256SUMS"; return 1
    fi
    want=$(awk -v f="$asset" '$2 == f || $2 == "*" f { print $1; exit }' "${tmp}/SHA256SUMS")
    if [ -z "$want" ]; then
        rm -rf "$tmp"; warn "the epitech release has no ${asset}"; return 1
    fi
    installed=""
    [ -x "${bin_dir}/epitech" ] && installed=$(sha256sum "${bin_dir}/epitech" 2>/dev/null | awk '{ print $1 }')
    if [ "$force" -eq 0 ] && [ "$installed" = "$want" ]; then
        rm -rf "$tmp"; ok "epitech up to date"; return 0
    fi
    if [ "$check_only" -eq 1 ]; then
        rm -rf "$tmp"; info "update available for epitech"; return 0
    fi
    if ! toolkit_fetch "${base}/${asset}" "${tmp}/${asset}"; then
        rm -rf "$tmp"; warn "could not download ${asset}"; return 1
    fi
    sum=$(sha256sum "${tmp}/${asset}" | awk '{ print $1 }')
    if [ "$sum" != "$want" ]; then
        rm -rf "$tmp"; warn "${asset} doesn't match the release's SHA256SUMS: not installed"; return 1
    fi
    chmod 755 "${tmp}/${asset}"
    got=$("${tmp}/${asset}" version 2>/dev/null)
    case "$got" in
        "epitech "*) ;;
        *) rm -rf "$tmp"; warn "the downloaded epitech doesn't run: not installed"; return 1 ;;
    esac
    mkdir -p "$bin_dir"
    # Through a rename: a running epitech keeps its open file.
    if ! mv -f "${tmp}/${asset}" "${bin_dir}/.epitech.new" || ! mv -f "${bin_dir}/.epitech.new" "${bin_dir}/epitech"; then
        rm -rf "$tmp" "${bin_dir}/.epitech.new"; warn "could not install epitech"; return 1
    fi
    rm -rf "$tmp"
    ok "${got} installed"
    return 0
}

# The bridge, called by the bash epitech-upgrade of older installs. Returns 1
# when the binary couldn't be installed or run (it still reports the missing
# packages first): the old upgrader then shows the failure instead of "all up
# to date", and carries on with its other steps.
upgrade_dump_tools() {
    local repo_dir="$1" check_only="${2:-0}" force="${3:-0}" missing rc=0
    local bin_dir="${PREFIX:-${HOME}/.local}/bin"
    if install_epitech_binary "$check_only" "$force"; then
        if [ "$check_only" -eq 0 ]; then
            "${bin_dir}/epitech" install --no-upgrade --plain \
                || { warn "epitech install failed: run it by hand"; rc=1; }
        fi
    else
        rc=1
        [ "$check_only" -eq 0 ] && warn "kept the current commands; the next epitech-upgrade tries the binary again"
    fi
    # shellcheck source=lib/system.sh
    [ -f "${repo_dir}/lib/system.sh" ] && . "${repo_dir}/lib/system.sh"
    missing=$(missing_packages "$repo_dir")
    if [ -n "$missing" ]; then
        info "packages the installer now adds are missing: $(install_hint "$missing")"
    fi
    return "$rc"
}
