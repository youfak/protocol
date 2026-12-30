#!/usr/bin/env bash

# Regenerate the Go code for every protocol module.
#
# This script is a convenience wrapper around the same pipeline as `mage go`.
# The module list is read from magefile.go (var protoModules) so the two entry
# points can never drift apart again, and the protoc version is checked against
# the pinned one so a mismatched toolchain fails instead of rewriting every
# "versions:" header.

PROTOC="${PROTOC:-protoc}"
EXPECTED_PROTOC_VERSION="33.0"

if ! command -v "$PROTOC" >/dev/null 2>&1; then
    echo "protoc not found; set PROTOC to the pinned binary" >&2
    exit 1
fi

got="$("$PROTOC" --version 2>/dev/null | tr -d '\r')"
want="libprotoc ${EXPECTED_PROTOC_VERSION}"
if [ "$got" != "$want" ]; then
    echo "protoc version mismatch: got '${got}', want '${want}'" >&2
    exit 1
fi

PROTO_NAMES=()
while IFS= read -r module; do
    PROTO_NAMES+=("$module")
done < <(sed -n '/^var protoModules = \[\]string{$/,/^}$/p' magefile.go | sed -n 's/^[[:space:]]*"\([A-Za-z0-9_]*\)",$/\1/p')

if [ "${#PROTO_NAMES[@]}" -eq 0 ]; then
    echo "no modules parsed from magefile.go" >&2
    exit 1
fi

for name in "${PROTO_NAMES[@]}"; do
 protoc --go_out=./${name} --go_opt=module=github.com/openimsdk/protocol/${name} ${name}/${name}.proto
  if [ $? -ne 0 ]; then
      echo "error processing ${name}.proto (go_out)"
      exit $?
  fi
done

# generate go-grpc

for name in "${PROTO_NAMES[@]}"; do
 protoc --go-grpc_out=./${name} --go-grpc_opt=module=github.com/openimsdk/protocol/${name} ${name}/${name}.proto
  if [ $? -ne 0 ]; then
      echo "error processing ${name}.proto (go-grpc_out)"
      exit $?
  fi
done

# Remove ",omitempty" from struct tags, but only when it is the last option of
# the tag. This must stay identical to removeOmitemptyTagsIn in magefile.go.
if [ "$(uname -s)" == "Darwin" ]; then
    find . -type f -name '*.pb.go' -exec sed -i '' 's/,omitempty"`/\"`/g' {} +
else
    find . -type f -name '*.pb.go' -exec sed -i 's/,omitempty"`/\"`/g' {} +
fi
