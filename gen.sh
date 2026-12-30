#!/usr/bin/env bash

# Regenerate the Go code for every protocol module.
#
# This script is a convenience wrapper around the same pipeline as `mage go`.
# The module list is read from magefile.go (var protoModules) so the two entry
# points can never drift apart again, and the protoc version is checked against
# the pinned one so a mismatched toolchain fails instead of rewriting every
# "versions:" header.

PROTOC="${PROTOC:-protoc}"
PROTOC_GEN_GO="${PROTOC_GEN_GO:-protoc-gen-go}"
PROTOC_GEN_GO_GRPC="${PROTOC_GEN_GO_GRPC:-protoc-gen-go-grpc}"
EXPECTED_PROTOC_VERSION="33.2"
# Keep these pins verbatim in step with protocVersion, protocGenGoVersion and
# protocGenGoGrpcVersion in magefile.go and with the constants in gen.cmd.
EXPECTED_PROTOC_GEN_GO_VERSION="v1.36.11"
EXPECTED_PROTOC_GEN_GO_GRPC_VERSION="v1.6.0"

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

# Both plugins rewrite the "versions:" header and the generated bodies, so a
# mismatched plugin fails here instead of silently rewriting every *.pb.go.
# The plugins print "<name> <version>"; protoc-gen-go also prints the ".exe"
# suffix on Windows, so only the last field is compared.
if ! command -v "$PROTOC_GEN_GO" >/dev/null 2>&1; then
    echo "protoc-gen-go not found; set PROTOC_GEN_GO to the pinned plugin" >&2
    exit 1
fi

got="$("$PROTOC_GEN_GO" --version 2>/dev/null | tr -d '\r')"
got="${got##* }"
case "$got" in
    v*) ;;
    *) got="v${got}" ;;
esac
if [ "$got" != "$EXPECTED_PROTOC_GEN_GO_VERSION" ]; then
    echo "protoc-gen-go version mismatch: got '${got}', want '${EXPECTED_PROTOC_GEN_GO_VERSION}'" >&2
    exit 1
fi

if ! command -v "$PROTOC_GEN_GO_GRPC" >/dev/null 2>&1; then
    echo "protoc-gen-go-grpc not found; set PROTOC_GEN_GO_GRPC to the pinned plugin" >&2
    exit 1
fi

got="$("$PROTOC_GEN_GO_GRPC" --version 2>/dev/null | tr -d '\r')"
got="${got##* }"
# A reported version without the leading "v" (protoc-gen-go-grpc prints
# "1.6.0") is normalised the same way as normalizeVersion in magefile.go.
# protoc-gen-go already prints "v1.36.11".
case "$got" in
    v*) ;;
    *) got="v${got}" ;;
esac
if [ "$got" != "$EXPECTED_PROTOC_GEN_GO_GRPC_VERSION" ]; then
    echo "protoc-gen-go-grpc version mismatch: got '${got}', want '${EXPECTED_PROTOC_GEN_GO_GRPC_VERSION}'" >&2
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
 "$PROTOC" --go_out=./${name} --go_opt=module=github.com/openimsdk/protocol/${name} ${name}/${name}.proto
  if [ $? -ne 0 ]; then
      echo "error processing ${name}.proto (go_out)"
      exit $?
  fi
done

# generate go-grpc

for name in "${PROTO_NAMES[@]}"; do
 "$PROTOC" --go-grpc_out=./${name} --go-grpc_opt=module=github.com/openimsdk/protocol/${name} ${name}/${name}.proto
  if [ $? -ne 0 ]; then
      echo "error processing ${name}.proto (go-grpc_out)"
      exit $?
  fi
done

# Remove ",omitempty" from every struct tag. This must stay identical to
# removeOmitemptyTagsIn in magefile.go and to gen.cmd.
if [ "$(uname -s)" == "Darwin" ]; then
    find . -type f -name '*.pb.go' -exec sed -i '' 's/,omitempty//g' {} +
else
    find . -type f -name '*.pb.go' -exec sed -i 's/,omitempty//g' {} +
fi
