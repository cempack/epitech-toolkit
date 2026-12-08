# shellcheck shell=bash
# Keeps this project's commands current. They are one Go binary now,
# ~/.local/bin/epitech, which epitech-upgrade, epitech-doctor,
# epitech-predeliver and epitech-mem link to: it is downloaded from the
# latest toolkit-v0.N release and checked against its SHA256SUMS. When that
# fails, the bash commands of the checkout are installed as before, and the
# next run tries again.
#
# epitech-upgrade calls upgrade_dump_tools. Versions of epitech-upgrade that
# predate it never update themselves, but they do source lib/neovim.sh from a
# fresh checkout, which calls this when the running epitech-upgrade has no
# do_tools: an old install catches up on its next weekly run.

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

# Copies src over dst through a temporary file and a rename: a running
# epitech-upgrade keeps reading its old file instead of a half-written one.
replace_command() {
    local src="$1" dst="$2" tmp
    tmp=$(mktemp "${dst}.XXXXXX") || return 1
    cp "$src" "$tmp" && chmod 755 "$tmp" && mv -f "$tmp" "$dst" || { rm -f "$tmp"; return 1; }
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

# Installs the epitech binary and links the command names to it. Prints
# what it did; returns 1, changing nothing, when the binary can't be
# downloaded, checked or run.
install_epitech_binary() {
    local check_only="${1:-0}" force="${2:-0}"
    local bin_dir="${PREFIX:-${HOME}/.local}/bin" arch asset base tmp sum want got installed name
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
    if [ "$force" -eq 0 ] && [ "$installed" = "$want" ] && [ -L "${bin_dir}/epitech-upgrade" ]; then
        rm -rf "$tmp"; ok "epitech up to date"; return 0
    fi
    if [ "$check_only" -eq 1 ]; then
        rm -rf "$tmp"
        if [ -n "$installed" ]; then
            info "update available for epitech"
        else
            info "update available: the epitech binary replaces the bash epitech-* commands"
        fi
        return 0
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
    replace_command "${tmp}/${asset}" "${bin_dir}/epitech" || { rm -rf "$tmp"; warn "could not install epitech"; return 1; }
    rm -rf "$tmp"
    # A link replaces each bash command through a rename: a running
    # epitech-upgrade keeps reading its old file.
    for name in epitech-upgrade epitech-doctor epitech-predeliver epitech-mem; do
        ln -sfn epitech "${bin_dir}/.${name}.link" && mv -Tf "${bin_dir}/.${name}.link" "${bin_dir}/${name}" \
            || { rm -f "${bin_dir}/.${name}.link"; warn "could not link ${name} to epitech"; return 1; }
    done
    ok "${got} installed; epitech-upgrade, -doctor, -predeliver and -mem now run it"
    return 0
}

# The bash epitech-* commands, from the checkout: what installs got before
# the binary, and the fallback when it can't be installed.
install_bash_tools() {
    local repo_dir="$1" check_only="${2:-0}" force="${3:-0}"
    local bin_dir="${PREFIX:-${HOME}/.local}/bin" tool name changed=0
    mkdir -p "$bin_dir"
    for tool in "${repo_dir}/epitech-upgrade" "${repo_dir}"/bin/epitech-*; do
        [ -f "$tool" ] || continue
        name=$(basename "$tool")
        if [ "$force" -eq 0 ] && cmp -s "$tool" "${bin_dir}/${name}"; then
            continue
        fi
        changed=1
        if [ "$check_only" -eq 1 ]; then
            info "update available for ${name}"
        elif replace_command "$tool" "${bin_dir}/${name}"; then
            ok "${name} updated"
        else
            warn "could not install ${name}"
            return 1
        fi
    done
    [ "$changed" -eq 0 ] && ok "epitech-* commands up to date"
    return 0
}

upgrade_dump_tools() {
    local repo_dir="$1" check_only="${2:-0}" force="${3:-0}" missing
    if ! install_epitech_binary "$check_only" "$force"; then
        warn "kept the bash epitech-* commands; the next epitech-upgrade tries the binary again"
        install_bash_tools "$repo_dir" "$check_only" "$force" || return 1
    fi
    # shellcheck source=lib/system.sh
    [ -f "${repo_dir}/lib/system.sh" ] && . "${repo_dir}/lib/system.sh"
    missing=$(missing_packages "$repo_dir")
    if [ -n "$missing" ]; then
        info "packages the installer now adds are missing: $(install_hint "$missing")"
    fi
    return 0
}
