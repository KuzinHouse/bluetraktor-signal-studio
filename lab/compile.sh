set -eu
d="$HOME/bth-source-time-20261111/target/release/deps"
rustc --edition=2021 -O lab/parse.rs -L "dependency=$d" --extern "bluetraktor_historian=$d/libbluetraktor_historian-9b22f083dab4edcb.rlib" --extern "serde_json=$d/libserde_json-9e423ace6a6aa68f.rlib" -o .tools/parse-usepi
