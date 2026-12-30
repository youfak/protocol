ge  @echo off
setlocal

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
    protoc --go_out=./%%i --go_opt=module=github.com/openimsdk/protocol/%%i %%i/%%i.proto
    if ERRORLEVEL 1 (
        echo error processing %%i.proto
        exit /b %ERRORLEVEL%
    )
)

rem Generate Go-grpc code

for %%i in (%PROTO_NAMES%) do (
    protoc --go-grpc_out=./%%i --go-grpc_opt=module=github.com/openimsdk/protocol/%%i %%i/%%i.proto
    if ERRORLEVEL 1 (
        echo error processing %%i.proto
        exit /b %ERRORLEVEL%
    )
 )


rem Replace "omitempty" in *.pb.go files with UTF-8 encoding
for /r %%f in (*.pb.go) do (
    powershell -Command "(Get-Content -Path '%%f' -Encoding UTF8) -replace ',omitempty', '' | Set-Content -Path '%%f' -Encoding UTF8"
)

endlocal
