#!/usr/bin/env bash
# Version comparison and the push-mode choice for .githooks/pre-push. Sourced, never run.
# Unit-tested with fixed inputs by internal/githooks/prepush_test.go.

# semver_parse <version>: prints "<major> <minor> <patch> <prerelease>" (prerelease may be empty) for
# "1.2.3", "v1.2.3", "1.2.3-rc.1" or "1.2.3+build"; returns 1 for anything else.
semver_parse() {
    local v="${1#v}"
    v="${v%%+*}"
    local core="${v%%-*}" pre=""
    [[ "$v" == *-* ]] && pre="${v#*-}"
    [[ "$core" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || return 1
    echo "${BASH_REMATCH[1]} ${BASH_REMATCH[2]} ${BASH_REMATCH[3]} $pre"
}

# prerelease_cmp <a> <b>: prints -1, 0 or 1 by semver rules for the part after the "-" ("" is a
# release, which is ahead of any prerelease): numeric identifiers compare as numbers and sort before
# alphanumeric ones, and a shorter list sorts before a longer one it is a prefix of.
prerelease_cmp() {
    local a="$1" b="$2"
    if [ "$a" = "$b" ]; then echo 0; return; fi
    if [ -z "$a" ]; then echo 1; return; fi
    if [ -z "$b" ]; then echo -1; return; fi
    local -a pa pb
    IFS=. read -r -a pa <<<"$a"
    IFS=. read -r -a pb <<<"$b"
    local i x y n=${#pa[@]}
    [ "${#pb[@]}" -gt "$n" ] && n=${#pb[@]}
    for ((i = 0; i < n; i++)); do
        x="${pa[i]-}"
        y="${pb[i]-}"
        if [ -z "$x" ]; then echo -1; return; fi
        if [ -z "$y" ]; then echo 1; return; fi
        if [[ "$x" =~ ^[0-9]+$ && "$y" =~ ^[0-9]+$ ]]; then
            if ((10#$x > 10#$y)); then echo 1; return; fi
            if ((10#$x < 10#$y)); then echo -1; return; fi
        elif [[ "$x" =~ ^[0-9]+$ ]]; then
            echo -1; return
        elif [[ "$y" =~ ^[0-9]+$ ]]; then
            echo 1; return
        elif [[ "$x" > "$y" ]]; then
            echo 1; return
        elif [[ "$x" < "$y" ]]; then
            echo -1; return
        fi
    done
    echo 0
}

# version_ahead <version> <other>: exit 0 when <version> is strictly ahead of <other>, 1 when it is
# equal or behind, 2 when either is not a version.
version_ahead() {
    local a b
    a="$(semver_parse "$1")" || return 2
    b="$(semver_parse "$2")" || return 2
    local -a x y
    read -r -a x <<<"$a"
    read -r -a y <<<"$b"
    local i
    for i in 0 1 2; do
        if ((x[i] > y[i])); then return 0; fi
        if ((x[i] < y[i])); then return 1; fi
    done
    [ "$(prerelease_cmp "${x[3]-}" "${y[3]-}")" = 1 ]
}

# newest_version <version>...: prints the highest of the arguments that are versions (empty when none).
newest_version() {
    local best="" v
    for v in "$@"; do
        semver_parse "$v" >/dev/null || continue
        if [ -z "$best" ] || version_ahead "$v" "$best"; then best="$v"; fi
    done
    echo "$best"
}

# prepush_mode <VERSION file contents> <tag>...: prints "dev <why>" when the release in VERSION is
# ahead of the newest v* tag (it is not on the Registry yet, so the scenarios must run the local
# build) and "published <why>" otherwise. Returns 1, printing why, when VERSION is not a version.
prepush_mode() {
    local version
    version="$(echo "$1" | tr -d '[:space:]')"
    shift
    if ! semver_parse "$version" >/dev/null; then
        echo "VERSION holds \"$version\", which is not a version like 1.2.3"
        return 1
    fi
    local newest
    newest="$(newest_version "$@")"
    if [ -z "$newest" ]; then
        echo "dev VERSION is $version and no v* tag exists yet, so $version is not released"
    elif version_ahead "$version" "$newest"; then
        echo "dev VERSION $version is ahead of the newest tag $newest, so $version is not on the Registry yet"
    else
        echo "published VERSION $version is not ahead of the newest tag $newest, so it is released"
    fi
}
