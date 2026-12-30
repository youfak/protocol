@echo off
setlocal

rem Pinned protobuf toolchain.
rem
rem Keep EXPECTED_PROTOC_VERSION, EXPECTED_PROTOC_GEN_GO_VERSION and
rem EXPECTED_PROTOC_GEN_GO_GRPC_VERSION verbatim in step with gen.sh and with
rem protocVersion, protocGenGoVersion and protocGenGoGrpcVersion in
rem magefile.go. A mismatched toolchain must fail here instead of silently
rem rewriting every "versions:" header and every generated body.
if not defined PROTOC set "PROTOC=protoc"
if not defined PROTOC_GEN_GO set "PROTOC_GEN_GO=protoc-gen-go"
if not defined PROTOC_GEN_GO_GRPC set "PROTOC_GEN_GO_GRPC=protoc-gen-go-grpc"
set "EXPECTED_PROTOC_VERSION=33.2"
set "EXPECTED_PROTOC_GEN_GO_VERSION=v1.36.11"
set "EXPECTED_PROTOC_GEN_GO_GRPC_VERSION=v1.6.0"

set "PROTOC_GOT="
for /f "tokens=1,2" %%v in ('%PROTOC% --version 2^>nul') do set "PROTOC_GOT=%%v %%w"
if not "%PROTOC_GOT%"=="libprotoc %EXPECTED_PROTOC_VERSION%" (
    echo protoc version mismatch: got "%PROTOC_GOT%", want "libprotoc %EXPECTED_PROTOC_VERSION%" 1>&2
    exit /b 1
)

rem The plugins print "<name> <version>"; protoc-gen-go also prints the ".exe"
rem suffix on Windows, so only the second token is compared. A missing plugin
rem leaves the variable empty and therefore fails the gate.
set "PLUGIN_GOT="
for /f "tokens=2" %%v in ('%PROTOC_GEN_GO% --version 2^>nul') do set "PLUGIN_GOT=%%v"
rem A reported version without the leading "v" is normalised the same way as
rem normalizeVersion in magefile.go; protoc-gen-go already prints "v1.36.11".
if not "%PLUGIN_GOT:~0,1%"=="v" set "PLUGIN_GOT=v%PLUGIN_GOT%"
if not "%PLUGIN_GOT%"=="%EXPECTED_PROTOC_GEN_GO_VERSION%" (
    echo protoc-gen-go version mismatch: got "%PLUGIN_GOT%", want "%EXPECTED_PROTOC_GEN_GO_VERSION%" 1>&2
    exit /b 1
)

set "PLUGIN_GOT="
for /f "tokens=2" %%v in ('%PROTOC_GEN_GO_GRPC% --version 2^>nul') do set "PLUGIN_GOT=%%v"
rem A reported version without the leading "v" (protoc-gen-go-grpc prints
rem "1.6.0") is normalised the same way as normalizeVersion in magefile.go.
if not "%PLUGIN_GOT:~0,1%"=="v" set "PLUGIN_GOT=v%PLUGIN_GOT%"
if not "%PLUGIN_GOT%"=="%EXPECTED_PROTOC_GEN_GO_GRPC_VERSION%" (
    echo protoc-gen-go-grpc version mismatch: got "%PLUGIN_GOT%", want "%EXPECTED_PROTOC_GEN_GO_GRPC_VERSION%" 1>&2
    exit /b 1
)

rem Define array elements
rem
rem This list used to drift from magefile.go: it was missing capability, device,
rem e2ee and lifecycle, so a Windows run of gen.cmd silently skipped four
rem modules and left their committed *.pb.go files stale. It now matches
rem `var protoModules` in magefile.go, which stays the single source of truth.
rem Keep the two in step: gen.sh derives the list from magefile.go, this file
rem cannot, so a new module must be added in both places.
set "PROTO_NAMES=attachment auth capability conversation device e2ee errinfo group jssdk lifecycle msg msggateway push relation rtc sdkws statistics third user wrapperspb"

rem Loop through each element in the array
for %%i in (%PROTO_NAMES%) do (
    %PROTOC% --go_out=./%%i --go_opt=module=github.com/openimsdk/protocol/%%i %%i/%%i.proto
    if ERRORLEVEL 1 (
        echo error processing %%i.proto
        exit /b %ERRORLEVEL%
    )
)

rem Generate Go-grpc code

for %%i in (%PROTO_NAMES%) do (
    %PROTOC% --go-grpc_out=./%%i --go-grpc_opt=module=github.com/openimsdk/protocol/%%i %%i/%%i.proto
    if ERRORLEVEL 1 (
        echo error processing %%i.proto
        exit /b %ERRORLEVEL%
    )
 )

rem Remove ",omitempty" from every struct tag. This must stay identical to
rem removeOmitemptyTagsIn in magefile.go and to the sed in gen.sh: replace the
rem text everywhere, rewrite only files that changed, and never add a BOM or
rem rewrite the line endings, so a Windows run matches a Linux run byte for byte.
for /r %%f in (*.pb.go) do (
    powershell -NoProfile -Command "$p = '%%f'; $t = [System.IO.File]::ReadAllText($p); $n = $t.Replace(',omitempty', ''); if ($n -ne $t) { [System.IO.File]::WriteAllText($p, $n, (New-Object System.Text.UTF8Encoding($false))) }"
)

endlocal
