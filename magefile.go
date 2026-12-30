//go:build mage
// +build mage

package main

import (
	"bytes"
	"fmt"
	"go/build"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var Default = InstallDepend

var Aliases = map[string]any{
	"go":     GenGo,
	"java":   GenJava,
	"kotlin": GenKotlin,
	"csharp": GenCSharp,
	"js":     GenJavaScript,
	"ts":     GenTypeScript,
	"swift":  GenSwift,

	"dep": InstallDepend,

	"m:go":     Meeting.GenGo,
	"m:java":   Meeting.GenJava,
	"m:kotlin": Meeting.GenKotlin,
	"m:csharp": Meeting.GenCSharp,
	"m:js":     Meeting.GenJavaScript,
	"m:ts":     Meeting.GenTypeScript,
	"m:swift":  Meeting.GenSwift,

	"verify": Verify,
}

// Langeuage target
// Define output directories for each target language
const (
	GO     = "go"
	JAVA   = "java"
	CSharp = "csharp"
	Kotlin = "kotlin"
	JS     = "js"
	TS     = "ts"
	RS     = "rust"
	SWIFT  = "swift"
)

// protoModules is the single source of truth for the modules that carry a
// <module>/<module>.proto file. gen.sh derives its own list from this block so
// the two generation entry points can never drift apart again: "statistics"
// used to be missing here, which meant `mage go` silently skipped
// statistics/statistics.pb.go.
var protoModules = []string{
	"attachment",
	"auth",
	"capability",
	"conversation",
	"device",
	"e2ee",
	"errinfo",
	"group",
	"jssdk",
	"lifecycle",
	"msg",
	"msggateway",
	"push",
	"relation",
	"rtc",
	"sdkws",
	"statistics",
	"third",
	"user",
	"wrapperspb",
}

// Pinned protobuf toolchain.
//
// The *.pb.go files committed to this repository were generated with exactly
// these versions. Regenerating with a different protoc rewrites the "versions:"
// header of every generated file and produces an unrelated diff: protobuf
// bumped the reported major version from 6 to 7 between v33.0 and v35.x, so
// protoc 35.1 writes "protoc v7.35.1" where the committed files say
// "protoc v6.33.x".
//
// The pin was moved from 33.0 / v1.36.10 / v1.5.1 to 33.2 / v1.36.11 / v1.6.0
// so that it matches the toolchain the upstream main line used for its
// "update rpc definitions" regeneration. Keeping the older pin would have made
// every merge with upstream rewrite 24 generated files with nothing but
// version headers plus the protoc-gen-go-grpc v1.6.0 change from
// status.Error to status.Errorf in the Unimplemented* methods.
const (
	// protocVersion is the version reported by `protoc --version`.
	protocVersion = "33.2"
	// protocGenGoVersion and protocGenGoGrpcVersion are the module versions
	// installed by `mage dep`.
	protocGenGoVersion     = "v1.36.11"
	protocGenGoGrpcVersion = "v1.6.0"
)

// protoFile returns the relative, forward-slash path of a module's .proto file.
//
// filepath.Join yields backslashes on Windows, and protoc records the argument
// verbatim in the "source:" header of every generated file. The committed files
// use forward slashes ("source: sdkws/sdkws.proto"), so a Windows run would
// otherwise rewrite every one of them.
func protoFile(module string) string {
	return module + "/" + module + ".proto"
}

// checkProtocVersion fails fast when the protoc that will be used is not the
// pinned one, instead of silently rewriting every generated header.
func checkProtocVersion(protoc string) error {
	out, err := exec.Command(protoc, "--version").Output()
	if err != nil {
		return fmt.Errorf("run %s --version: %w", protoc, err)
	}
	got := strings.TrimSpace(string(out))
	want := "libprotoc " + protocVersion
	if got != want {
		return fmt.Errorf("protoc version mismatch: got %q, want %q; the committed *.pb.go files were generated with %s (see protocVersion in magefile.go)", got, want, want)
	}
	return nil
}

// reportedVersion returns the version token of a tool's `--version` output.
//
// protoc-gen-go reports "protoc-gen-go.exe v1.36.11" on Windows and
// "protoc-gen-go v1.36.11" elsewhere, while protoc-gen-go-grpc reports
// "protoc-gen-go-grpc 1.6.0". Comparing the last whitespace-separated token
// keeps the check identical on every platform and ignores the binary suffix.
func reportedVersion(out string) string {
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return ""
	}
	return normalizeVersion(fields[len(fields)-1])
}

// normalizeVersion gives a reported version the leading "v" carried by the
// pinned go install versions, so protoc-gen-go-grpc's "1.6.0" compares equal
// to protocGenGoGrpcVersion = "v1.6.0". gen.sh and gen.cmd apply the same rule.
func normalizeVersion(v string) string {
	if strings.HasPrefix(v, "v") {
		return v
	}
	return "v" + v
}

// checkPluginVersion fails fast when the plugin that will rewrite the
// generated files is not the pinned one.
func checkPluginVersion(name, want string) error {
	plugin, err := getToolPath(name)
	if err != nil {
		return fmt.Errorf("find %s: %w; run `mage dep` to install the pinned plugin", name, err)
	}
	out, err := exec.Command(plugin, "--version").Output()
	if err != nil {
		return fmt.Errorf("run %s --version: %w", plugin, err)
	}
	got := reportedVersion(string(out))
	if got != want {
		return fmt.Errorf("%s version mismatch: got %q, want %q; the committed *.pb.go files were generated with %s (see the pinned toolchain in magefile.go)", name, got, want, want)
	}
	return nil
}

// checkPluginVersions fails fast unless both protoc plugins report the pinned
// versions, so a mismatched plugin cannot silently rewrite every generated file.
func checkPluginVersions() error {
	if err := checkPluginVersion("protoc-gen-go", protocGenGoVersion); err != nil {
		return err
	}
	return checkPluginVersion("protoc-gen-go-grpc", protocGenGoGrpcVersion)
}

// install proto plugin
func InstallDepend() error {
	log.SetOutput(os.Stdout)
	// log.SetFlags(log.Lshortfile)

	// log.Println("installing protoc-gen-go and protoc-gen-go-grpc")
	log.Println("installing protobuf dependencies in Go.")

	// The versions are pinned. `mage dep` used to install @latest, which made
	// regeneration irreproducible.
	cmds := [][]string{
		{"install", "google.golang.org/protobuf/cmd/protoc-gen-go@" + protocGenGoVersion},
		{"install", "google.golang.org/grpc/cmd/protoc-gen-go-grpc@" + protocGenGoGrpcVersion},
	}

	for _, cmdArgs := range cmds {
		cmd := exec.Command("go", cmdArgs...)

		// log.Println("running command:", "go", cmdArgs)
		connectStd(cmd)

		if err := cmd.Run(); err != nil {
			log.Printf("command %v error: %v", cmdArgs, err)
			return err
		}
	}

	return nil
}

func GenDocs() error {
	log.SetOutput(os.Stdout)
	log.SetFlags(log.Lshortfile)
	log.Println("Generating documentation from proto files")

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}

	docsOutDir := filepath.Join(".", "docs")

	for _, module := range protoModules {
		if err := os.MkdirAll(filepath.Join(docsOutDir, module), 0755); err != nil {
			return err
		}

		args := []string{
			// "--doc_out=" + filepath.Join(docsOutDir, module),
			"--doc_out=" + filepath.Join(docsOutDir),
			"--doc_opt=markdown," + strings.Join([]string{module, "md"}, "."),
			protoFile(module),
		}
		// log.Println(protoc, args)

		cmd := exec.Command(protoc, args...)
		connectStd(cmd)
		if err := cmd.Run(); err != nil {
			log.Printf("Error generating documentation for module %s: %v\n", module, err)
			continue
		}
	}

	return nil
}

// Generate code for all languages (Go, Java, C#, JS, TS) from protobuf files.
func AllProtobuf() error {
	if err := GenGo(); err != nil {
		return err
	}
	if err := GenJava(); err != nil {
		return err
	}
	if err := GenCSharp(); err != nil {
		return err
	}
	if err := GenJavaScript(); err != nil {
		return err
	}
	if err := GenTypeScript(); err != nil {
		return err
	}
	return nil
}

// Generate Go code from protobuf files.
func GenGo() error {
	log.SetOutput(os.Stdout)
	// log.SetFlags(log.Lshortfile)
	log.Println("Generating Go code from proto files")

	// goOutDir := filepath.Join(protoDir, GO)

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}
	if err := checkProtocVersion(protoc); err != nil {
		return err
	}
	if err := checkPluginVersions(); err != nil {
		return err
	}

	for _, module := range protoModules {
		args := []string{
			// "--proto_path=" + filepath.Join(".", module),
			"--go_out=" + filepath.Join(".", module),
			"--go-grpc_out=" + filepath.Join(".", module),
			"--go_opt=module=github.com/openimsdk/protocol/" + strings.Join([]string{module}, "/"),
			"--go-grpc_opt=module=github.com/openimsdk/protocol/" + strings.Join([]string{module}, "/"),
			protoFile(module),
		}
		// log.Println("protoc args", args)

		cmd := exec.Command(protoc, args...)
		connectStd(cmd)

		if err := cmd.Run(); err != nil {
			log.Printf("Error generating Go code for module %s: %v\n", module, err)
			continue
		}
	}

	if err := removeOmitemptyTags(); err != nil {
		log.Println("Remove Omitempty is Error", err)
		return err
	} else {
		log.Println("Remove Omitempty is Success")
	}

	return nil
}

// Generate Java code from protobuf files.
func GenJava() error {
	log.SetOutput(os.Stdout)
	// log.SetFlags(log.Lshortfile)
	log.Println("Generating Java code from proto files")

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}

	for _, module := range protoModules {
		javaOutDir := filepath.Join(".", module, JAVA)

		if err := os.MkdirAll(javaOutDir, 0755); err != nil {
			return err
		}

		args := []string{
			"--java_out=lite:" + javaOutDir,
			protoFile(module),
		}
		log.Println(javaOutDir)

		cmd := exec.Command(protoc, args...)
		connectStd(cmd)
		if err := cmd.Run(); err != nil {
			log.Printf("Error generating Java code for module %s: %v\n", module, err)
			continue
		}
	}

	return nil
}

// Generate Kotlin code from protobuf files.
func GenKotlin() error {
	log.SetOutput(os.Stdout)
	// log.SetFlags(log.Lshortfile)
	log.Println("Generating Kotlin code from proto files")

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}

	for _, module := range protoModules {
		kotlinOutDir := filepath.Join(".", module, Kotlin)

		if err := os.MkdirAll(kotlinOutDir, 0755); err != nil {
			return err
		}

		args := []string{
			"--kotlin_out=" + kotlinOutDir,
			protoFile(module),
		}

		cmd := exec.Command(protoc, args...)
		connectStd(cmd)
		if err := cmd.Run(); err != nil {
			log.Printf("Error generating Kotlin code for module %s: %v\n", module, err)
			continue
		}
	}

	return nil
}

// Generate C# code from protobuf files.
func GenCSharp() error {
	log.SetOutput(os.Stdout)
	// log.SetFlags(log.Lshortfile)
	log.Println("Generating C# code from proto files")

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}

	for _, module := range protoModules {
		csharpOutDir := filepath.Join(".", module, CSharp)

		if err := os.MkdirAll(csharpOutDir, 0755); err != nil {
			return err
		}

		args := []string{
			"--csharp_out=" + csharpOutDir,
			protoFile(module),
		}

		cmd := exec.Command(protoc, args...)
		connectStd(cmd)

		if err := cmd.Run(); err != nil {
			log.Printf("Error generating C# code for module %s: %v\n", module, err)
			continue
		}
	}

	return nil
}

func GenJavaScript() error {
	log.SetOutput(os.Stdout)
	// log.SetFlags(log.Lshortfile)
	log.Println("Generating JavaScript code from proto files")

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}

	jsDir := filepath.Join(".", "pb", "js")
	args := []string{
		"--js_out=import_style=commonjs,binary:" + jsDir,
	}

	if err := os.MkdirAll(jsDir, 0755); err != nil {
		return err
	}

	for _, module := range protoModules {
		jsOutDir := filepath.Join(".", module, JS)

		if err := os.MkdirAll(jsOutDir, 0755); err != nil {
			return err
		}

		args = append(args,
			protoFile(module))
	}

	cmd := exec.Command(protoc, args...)
	connectStd(cmd)

	if err := cmd.Run(); err != nil {
		// log.Printf("Error generating JS code for module %s: %v\n", module, err)
		log.Panicf("Error generating JS code: %v\n", err)
		// continue
	}

	return nil
}

// Need to install `ts-proto`.
// Generate TypeScript code from protobuf files.
func GenTypeScript() error {
	log.SetOutput(os.Stdout)
	log.SetFlags(log.Lshortfile)
	log.Println("Generating TypeScript code from proto files")

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}

	tsProto := filepath.Join(".", "node_modules", ".bin", "protoc-gen-ts_proto")

	if runtime.GOOS == "windows" {
		tsProto = filepath.Join(".", "node_modules", ".bin", "protoc-gen-ts_proto.cmd")
	}

	if _, err := os.Stat(tsProto); err != nil {
		log.Println("tsProto Not Found. Error: ", err, " tsProto Path: ", tsProto)
		return err
	}

	for _, module := range protoModules {
		// tsOutDir := filepath.Join(".", module, TS)
		tsOutDir := filepath.Join("pb", TS)

		if err := os.MkdirAll(tsOutDir, 0755); err != nil {
			return err
		}

		args := []string{
			"--plugin=protoc-gen-ts_proto=" + tsProto,
			"--ts_proto_opt=messages=true,outputJsonMethods=false,outputPartialMethods=false,outputClientImpl=false,outputEncodeMethods=false,useOptionals=messages",
			"--ts_proto_out=" + tsOutDir,
			protoFile(module),
		}

		cmd := exec.Command(protoc, args...)
		connectStd(cmd)
		if err := cmd.Run(); err != nil {
			log.Printf("Error generating TypeScript code for module %s: %v\n", module, err)
			continue
		}
	}

	return nil
}

// Generate Swift code from protobuf files.
func GenSwift() error {
	// Configure logging
	log.SetOutput(os.Stdout)
	// log.SetFlags(log.Lshortfile)
	log.Println("Generating Swift code from proto files")

	// Find protoc and Swift plugin paths
	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}

	// Iterate over proto modules to generate Swift code
	for _, module := range protoModules {
		swiftOutDir := filepath.Join(".", module, SWIFT)

		modulePath := protoFile(module)

		// Ensure the output directory for the module exists
		if err := os.MkdirAll(swiftOutDir, 0755); err != nil {
			return err
		}

		// Prepare protoc command
		args := []string{
			"--swift_out=" + swiftOutDir,
			"--swift_opt=Visibility=" + "Public",
			modulePath,
		}

		cmd := exec.Command(protoc, args...)
		connectStd(cmd) // Connect command's output to standard output for logging

		// Run the command and handle errors
		if err := cmd.Run(); err != nil {
			log.Printf("Error generating Swift code for module %s: %v\n", module, err)
			continue
		}

		log.Printf("Successfully generated Swift code for module %s\n", module)
	}

	return nil
}

// Generate Harmony JavaScript code from protobuf files.
// Note: please install pbjs and pbts command first
// Reference Link: https://ohpm.openharmony.cn/#/cn/detail/@ohos%2Fprotobufjs
func GenHarmonyTS() error {
	log.SetOutput(os.Stdout)
	log.SetFlags(log.Lshortfile)

	log.Println("Generating Harmony TypeScript code from proto files")

	// Generate js

	outJSFile := "proto.js"
	args := []string{
		"-t", "static-module",
		"-w", "es6",
		"-o", outJSFile}

	for _, module := range protoModules {
		args = append(args, protoFile(module))
	}

	jscmd := exec.Command("pbjs", args...)
	jscmd.Env = os.Environ()
	connectStd(jscmd)

	log.Println("Running harmony js command", jscmd.String())
	if err := jscmd.Run(); err != nil {
		log.Printf("Error generating Harmony JS code: %v\n", err)
	}

	// Generate ts definition
	outTSDefFile := "proto.d.ts"
	tscmd := exec.Command("pbts",
		outJSFile,
		"-o", outTSDefFile,
	)

	tscmd.Env = os.Environ()
	connectStd(tscmd)

	log.Println("Running harmony ts command", tscmd.String())
	if err := tscmd.Run(); err != nil {
		log.Printf("Error generating Harmony TS code: %v\n", err)
	}

	// Modify the generated files
	// 1

	replaceStr := func(filePath, oldStr, newStr string) {
		content, err := os.ReadFile(filePath)
		if err != nil {
			log.Panic("failed to read file: %w", err)
		}

		originalContent := string(content)
		modifiedContent := strings.Replace(originalContent, oldStr, newStr, 1) // replace only once

		if originalContent == modifiedContent {
			return
		}
		err = os.WriteFile(filePath, []byte(modifiedContent), 0644)
		if err != nil {
			log.Panic("failed to write file: %w", err)
		}
	}
	replaceStr(outJSFile, "import * as $protobuf from \"protobufjs/minimal\";", "import { index } from \"@ohos/protobufjs\"; \nconst $protobuf = index; \n import Long from 'long';\n$protobuf.util.Long=Long \n$protobuf.configure()")
	replaceStr(outTSDefFile, "import * as $protobuf from \"protobufjs\";\nimport Long = require(\"long\");", "import * as $protobuf from \"@ohos/protobufjs\"\nimport Long from 'long';")

	return nil
}

// Verify regenerates every module into a temporary directory and reports the
// files that differ from the working tree. It never writes to the repository,
// so it is safe to use as the "regenerate and compare" gate.
func Verify() error {
	log.SetOutput(os.Stdout)
	log.Println("Verifying that the committed *.pb.go files match a fresh generation")

	protoc, err := getToolPath("protoc")
	if err != nil {
		return err
	}
	if err := checkProtocVersion(protoc); err != nil {
		return err
	}
	if err := checkPluginVersions(); err != nil {
		return err
	}

	workDir, err := os.Getwd()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "protocol-verify-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			log.Println("cleanup temporary directory failed:", err)
		}
	}()

	for _, module := range protoModules {
		src, err := os.ReadFile(filepath.Join(workDir, module, module+".proto"))
		if err != nil {
			return err
		}
		moduleDir := filepath.Join(tmp, module)
		if err := os.MkdirAll(moduleDir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(moduleDir, module+".proto"), src, 0o644); err != nil {
			return err
		}
	}

	for _, module := range protoModules {
		args := []string{
			"--proto_path=" + tmp,
			"--go_out=" + filepath.Join(tmp, module),
			"--go-grpc_out=" + filepath.Join(tmp, module),
			"--go_opt=module=github.com/openimsdk/protocol/" + module,
			"--go-grpc_opt=module=github.com/openimsdk/protocol/" + module,
			protoFile(module),
		}
		cmd := exec.Command(protoc, args...)
		connectStd(cmd)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("generate %s: %w", module, err)
		}
	}

	if err := removeOmitemptyTagsIn(tmp); err != nil {
		return err
	}

	var mismatched []string
	for _, module := range protoModules {
		entries, err := os.ReadDir(filepath.Join(tmp, module))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".pb.go") {
				continue
			}
			generated, err := os.ReadFile(filepath.Join(tmp, module, entry.Name()))
			if err != nil {
				return err
			}
			rel := filepath.Join(module, entry.Name())
			committed, err := os.ReadFile(filepath.Join(workDir, rel))
			if err != nil {
				mismatched = append(mismatched, rel+" (missing in the working tree)")
				continue
			}
			if !bytes.Equal(normalizeLineEndings(generated), normalizeLineEndings(committed)) {
				mismatched = append(mismatched, rel)
			}
		}
	}

	if len(mismatched) > 0 {
		for _, name := range mismatched {
			log.Println("out of date:", name)
		}
		return fmt.Errorf("%d generated file(s) do not match a fresh generation; run `mage go` and commit the result", len(mismatched))
	}
	log.Println("all generated files match a fresh generation")
	return nil
}

// normalizeLineEndings converts CRLF to LF so the comparison matches what git
// does when core.autocrlf is enabled.
func normalizeLineEndings(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

// ------------------
func connectStd(cmd *exec.Cmd) {
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
}

func getWorkDirToolPath(name string) string {
	toolPath := ""
	workDir, err := os.Getwd()
	if err != nil {
		log.Println("Error", err)
		return toolPath
	}
	toolsPath := filepath.Join(workDir, "tools")
	filepath.Walk(toolsPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if strings.TrimSuffix(info.Name(), filepath.Ext(info.Name())) == name {
			toolPath = path
		}
		return nil
	})

	return toolPath
}

func getToolPath(name string) (string, error) {
	// Get in work dir.
	toolPath := getWorkDirToolPath(name)
	if toolPath != "" {
		return toolPath, nil
	}

	// Get in env path.
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}

	// check under gopath
	gopath := os.Getenv("GOPATH")
	if gopath == "" {
		gopath = build.Default.GOPATH
	}
	p := filepath.Join(gopath, "bin", name)

	if _, err := os.Stat(p); err != nil {
		return "", err
	}

	return p, nil
}

func removeOmitemptyTags() error {
	return removeOmitemptyTagsIn(".")
}

// removeOmitemptyTagsIn strips every ",omitempty" from generated struct tags.
//
// This matches gen.cmd, which replaces ",omitempty" with the empty string
// everywhere, and it is the rule the artifacts on the upstream main line
// follow. The earlier trailing-only rule kept ",omitempty" on map fields, so
// this repository differed from the upstream main line in 25 map fields across
// auth, group, msg, sdkws, third and user.
//
// Stripping it everywhere means a nil map serializes as null and an empty map
// as {} instead of both being omitted.
func removeOmitemptyTagsIn(root string) error {
	// protoGoDir := filepath.Join(protoDir, GO) // "./proto/go"

	re := regexp.MustCompile(",omitempty")

	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			fmt.Println("access path error:", err)
			return err
		}
		if !info.IsDir() && strings.HasSuffix(path, ".pb.go") {
			input, err := os.ReadFile(path)
			if err != nil {
				fmt.Println("ReadFile error. Path: %s, Error %v", path, err)
				return err
			}

			output := re.ReplaceAllString(string(input), "")

			// check replace is happened
			if string(input) != output {
				err = os.WriteFile(path, []byte(output), info.Mode())
				if err != nil {
					fmt.Printf("Error writing file: %s, error: %v\n", path, err)
					return err
				}
				// fmt.Println("Modified file:", path)
			}
		}

		return nil
	})
}
