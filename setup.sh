#!/bin/sh
set -eu

release=v26.1
revision=b34565bfaca5da9ed894a326e3ba0dfe459550a4
upstream=https://github.com/JayDDee/cpuminer-opt

usage() {
    cat <<'HELP'
Usage: ./setup.sh [--miner PATH | --miner-source DIRECTORY] [--address PUBLIC_ADDRESS] [--no-start]

Setup checks bin/ and PATH for cpuminer-opt. On macOS it builds the pinned
upstream release if needed. Use --miner for a prebuilt executable or
--miner-source for a reviewed local checkout. See README.md for dependencies.
HELP
}

fail() {
    printf 'Setup error: %s\n' "$*" >&2
    exit 1
}

manual() {
    fail "$* See README.md for manual installation, then rerun with --miner /absolute/path/to/cpuminer or --miner-source DIRECTORY."
}

os=$(uname -s)
arch=$(uname -m)
if [ "$os/$arch" = Darwin/x86_64 ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || :)" = 1 ]; then
    echo 'Apple Silicon detected under Rosetta. Relaunching setup natively.'
    exec /usr/bin/arch -arm64 /bin/sh "$0" "$@"
fi

miner=${MINING_EXECUTABLE:-}
address=${MINING_PAYOUT_ADDRESS:-}
source_dir=
start=yes
while [ "$#" -gt 0 ]; do
    case "$1" in
        --miner|--miner-source|--address)
            [ "$#" -ge 2 ] || { usage >&2; exit 2; }
            case "$1" in
                --miner) miner=$2 ;;
                --miner-source) source_dir=$2 ;;
                --address) address=$2 ;;
            esac
            shift 2 ;;
        --no-start) start=no; shift ;;
        -h|--help) usage; exit 0 ;;
        *) usage >&2; exit 2 ;;
    esac
done

case "$os/$arch" in
    Darwin/arm64|Linux/aarch64) goarch=arm64 ;;
    Darwin/x86_64|Linux/x86_64) goarch=amd64 ;;
    *) fail "cpuminer-opt setup does not support $os/$arch." ;;
esac
echo "mining-agent setup on $os/$arch (upstream $release)"
command -v go >/dev/null 2>&1 || fail 'Install Go 1.24 or newer from https://go.dev/dl/ and rerun setup.'
[ -z "$source_dir" ] || [ -z "$miner" ] || fail 'Choose either --miner or --miner-source.'

if [ -n "$miner" ] && [ -f "$miner" ]; then
    miner=$(CDPATH='' cd -- "$(dirname -- "$miner")" && pwd)/$(basename -- "$miner")
fi
if [ -n "$source_dir" ]; then
    source_dir=$(CDPATH='' cd -- "$source_dir" && pwd) || fail 'Could not open the supplied source directory.'
fi

cd -- "$(dirname -- "$0")"
mkdir -p bin
agent=./bin/mining-agent
local_miner=$PWD/bin/cpuminer-opt
echo 'Building mining-agent...'
CGO_ENABLED=0 GOARCH=$goarch GOOS=$(printf '%s' "$os" | tr '[:upper:]' '[:lower:]') \
    go build -trimpath -o "$agent" ./cmd/mining-agent || fail 'Could not build mining-agent. Check the Go build output above.'

work=
cleanup() {
    if [ -n "$work" ]; then rm -rf -- "$work"; fi
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

build_source() {
    missing=
    for tool in make autoconf autoheader automake aclocal; do
        command -v "$tool" >/dev/null 2>&1 || missing="$missing $tool"
    done
    [ -z "$missing" ] || manual "Missing build tools:$missing."
    dep_cflags=
    dep_ldflags=
    case "$os/$arch" in
        Darwin/*)
            xcode-select -p >/dev/null 2>&1 || manual 'Install the Apple Command Line Tools with xcode-select --install.'
            command -v pkg-config >/dev/null 2>&1 || manual 'Install pkgconf with brew install pkgconf.'
            pkg-config --exists gmp jansson || manual 'Install GMP and Jansson with brew install gmp jansson, or set PKG_CONFIG_PATH for your installation.'
            dep_cflags=$(pkg-config --cflags gmp jansson)
            dep_ldflags=$(pkg-config --libs-only-L gmp jansson)
            ;;
    esac

    case "$os/$arch" in
        Darwin/arm64)
            CC=${CC:-clang}
            CXX=${CXX:-clang++}
            flags='-O3 -march=armv8.4-a+crypto+sha3 -Wall'
            ;;
        Darwin/x86_64)
            if [ -z "${CC:-}" ]; then
                gcc_dir=$(brew --prefix gcc 2>/dev/null || :)
                gcc_major=0
                for gcc in "${gcc_dir:-/usr/local/opt/gcc}"/bin/gcc-[0-9]*; do
                    [ -x "$gcc" ] || continue
                    major=${gcc##*-}
                    case "$major" in *[!0-9]*) continue ;; esac
                    if [ "$major" -gt "$gcc_major" ]; then
                        CC=$gcc
                        gcc_major=$major
                    fi
                done
            fi
            [ -n "${CC:-}" ] || manual 'Install GNU GCC with brew install gcc, or set CC and CXX to a GNU GCC compiler pair.'
            CXX=${CXX:-${CC%gcc*}g++${CC##*gcc}}
            if "$CC" --version 2>/dev/null | grep -qi clang; then
                manual 'Intel macOS requires GNU GCC. Set CC and CXX to the versioned gcc and g++ binaries.'
            fi
            flags='-O3 -march=native -Wall'
            ;;
        *)
            CC=${CC:-cc}
            CXX=${CXX:-c++}
            flags='-O3 -march=native -Wall'
            ;;
    esac
    command -v "$CC" >/dev/null 2>&1 && command -v "$CXX" >/dev/null 2>&1 ||
        manual "Could not find the configured C and C++ compilers ($CC and $CXX)."

    echo "Checking compiler and development libraries with $CC..."
    # Compiler options and pkg-config output intentionally expand into separate arguments.
    if ! "$CC" ${CPPFLAGS:-} $dep_cflags ${CFLAGS:-$flags} ${LDFLAGS:-} $dep_ldflags \
        -x c - -o "$work/dependency-check" -lcurl -lz -ljansson -lgmp <<'CHECK'
#include <curl/curl.h>
#include <gmp.h>
#include <jansson.h>
#include <zlib.h>
int main(void) {
    mpz_t number;
    mpz_init(number);
    mpz_clear(number);
    return !curl_version() || !json_object() || !zlibVersion();
}
CHECK
    then
        manual 'Could not compile and link against libcurl, zlib, Jansson and GMP. Check the compiler output above and install the development libraries for your architecture.'
    fi

    if [ -z "$source_dir" ]; then
        echo "No macOS binary was published for $release. Fetching official source..."
        source_dir=$work/source
        git clone --quiet --depth 1 --branch "$release" "$upstream.git" "$source_dir" ||
            manual "Could not fetch cpuminer-opt $release from GitHub."
        [ "$(git -C "$source_dir" rev-parse HEAD)" = "$revision" ] ||
            manual "The upstream tag $release does not match pinned commit $revision."
    fi

    echo "Building cpuminer-opt in $source_dir..."
    (
        cd "$source_dir" &&
        sh ./autogen.sh &&
        CC="$CC" CXX="$CXX" CFLAGS="${CFLAGS:-$flags}" CPPFLAGS="${CPPFLAGS:-} $dep_cflags" \
            LDFLAGS="${LDFLAGS:-} $dep_ldflags" ./configure --with-curl=/usr &&
        make -j2
    ) || manual 'The cpuminer-opt build failed. Review the build output above.'
    miner=$source_dir/cpuminer
}

configured=
if [ -e config.yaml ]; then
    configured=$("$agent" --configured-miner) || fail 'Fix config.yaml and rerun setup.'
    if [ -n "$configured" ]; then
        [ -z "$miner$source_dir" ] || fail 'config.yaml already sets mining_executable. Clear that setting to install a replacement with setup.'
        "$agent" --check-miner "$configured" >/dev/null ||
            fail 'Fix mining_executable in config.yaml or clear it to let setup find or install a miner.'
        echo "Using the miner configured in config.yaml ($configured)."
    fi
fi

if [ -z "$configured" ]; then
    if [ -z "$miner$source_dir" ]; then
        for candidate in "$local_miner" cpuminer-opt cpuminer; do
            if detected=$("$agent" --check-miner "$candidate" 2>/dev/null); then
                miner=$detected
                echo "Detected cpuminer-opt at $miner"
                break
            fi
        done
    fi
    if [ -z "$miner" ]; then
        work=$(mktemp -d "$PWD/bin/.cpuminer-build.XXXXXX")
        if [ -z "$source_dir" ]; then
            [ "$os" = Darwin ] || manual 'No compatible cpuminer-opt was found on Linux.'
            command -v git >/dev/null 2>&1 || manual 'Install Git to fetch the pinned upstream source.'
        else
            [ -f "$source_dir/autogen.sh" ] || manual "Missing upstream autogen.sh in $source_dir."
        fi
        build_source
    fi
    if [ "$miner" = "$local_miner" ]; then
        "$agent" --check-miner "$local_miner" >/dev/null ||
            manual 'The local executable failed the SHA-256d check.'
    else
        echo "Installing cpuminer-opt into bin/..."
        [ ! -d "$local_miner" ] || manual "Expected a file at $local_miner, but found a directory."
        miner=$("$agent" --check-miner "$miner") || manual 'The selected executable failed the SHA-256d check.'
        if [ -z "$work" ]; then work=$(mktemp -d "$PWD/bin/.cpuminer-install.XXXXXX"); fi
        install -m 755 "$miner" "$work/cpuminer-opt"
        "$agent" --check-miner "$work/cpuminer-opt" >/dev/null ||
            manual 'The copied binary failed verification. Make sure its runtime libraries are available.'
        mv -f -- "$work/cpuminer-opt" "$local_miner"
    fi
fi
echo 'Verified cpuminer-opt SHA-256d support.'

if [ ! -e config.yaml ]; then
    if [ -z "$address" ]; then
        [ -t 0 ] || fail 'Pass --address PUBLIC_ADDRESS.'
        printf 'Public mainnet Bitcoin receiving address: '
        IFS= read -r address
    fi
    case "$address" in
        ''|*[!a-zA-Z0-9]*) fail 'Enter a public mainnet Bitcoin receiving address.' ;;
    esac
    (
        umask 077
        set -C
        printf "payout_address: '%s'\n" "$address" > config.yaml
    ) || fail 'Could not create config.yaml.'
    "$agent" --configured-miner >/dev/null || fail 'Fix config.yaml and rerun setup.'
    echo 'Created config.yaml with localhost API and one mining thread.'
else
    echo 'Using existing config.yaml.'
fi

cleanup
work=
chmod +x ./mine || fail 'Could not prepare the ./mine launcher.'
if [ "$os" = Darwin ]; then
    echo 'macOS CPU temperature monitoring is built in and uses AppleSMC automatically.'
    if [ "$start" = no ]; then
        echo 'Checking the CPU sensor without starting mining...'
        ./mine check || echo 'Installation prepared. Resolve the preflight error above before mining.' >&2
    fi
fi
echo 'The agent and miner shut down when a CPU reading reaches the configured limit (at most 75°C).'
cat <<'QUICK'
Quick start
    ./mine check
    ./mine start
    ./mine start --threads 4
    ./mine start --threads 4 --lan
    ./mine status
    ./mine stop
    ./mine help
QUICK
if [ "$start" = yes ]; then
    echo 'Checking configuration and CPU temperature before mining...'
    exec ./mine start
fi
