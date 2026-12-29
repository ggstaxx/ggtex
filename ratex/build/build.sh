#!/bin/sh
# Builds ../ratex.wasm, which package ratex embeds, from this crate. It
# needs cargo with the wasm32-unknown-unknown target and lld, which the
# flake's build shell has: nix develop .#build -c ratex/build/build.sh
set -eu
cd "$(dirname "$0")"
# The paths a panic would name are this machine's: the module is the same
# wherever it is built.
export RUSTFLAGS="--remap-path-prefix=${CARGO_HOME:-$HOME/.cargo}=/cargo --remap-path-prefix=$PWD=/ratex"
cargo build --release --locked --target wasm32-unknown-unknown
install -m 644 target/wasm32-unknown-unknown/release/ggtex_ratex.wasm ../ratex.wasm
