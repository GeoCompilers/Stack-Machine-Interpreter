package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"stack-machine-interpreter/internal/compiler"
)

const usage = `Usage:
  compiler.exe -code "path_to_ast_json" [-format json|text|arm64] [-output "path_to_code"]
  compiler.exe --help

Without -output, the generated program is written to stdout.
The default format is json. Text shows instructions and stack depths after them. ARM64 emits assembly for macOS.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	options, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		if _, err := io.WriteString(stdout, usage); err != nil {
			return report(stderr, err)
		}
		return 0
	}
	if err != nil {
		return report(stderr, err)
	}
	code, err := os.ReadFile(options.code)
	if err != nil {
		return report(stderr, fmt.Errorf("read AST: %w", err))
	}
	compile := compiler.Compile
	switch options.format {
	case "arm64":
		compile = compiler.CompileARM64
	case "text":
		compile = compiler.CompileListing
	}
	program, err := compile(code)
	if err != nil {
		return report(stderr, fmt.Errorf("compile: %w", err))
	}
	if options.output == "" {
		n, err := stdout.Write(program)
		if err == nil && n != len(program) {
			err = io.ErrShortWrite
		}
		if err != nil {
			return report(stderr, fmt.Errorf("write program: %w", err))
		}
		return 0
	}
	if err := os.WriteFile(options.output, program, 0600); err != nil {
		return report(stderr, fmt.Errorf("write program: %w", err))
	}
	return 0
}

type compileOptions struct {
	code, output, format string
}

func parseArgs(args []string) (compileOptions, error) {
	flags := flag.NewFlagSet("compiler.exe", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	code := flags.String("code", "", "path to JSON AST")
	output := flags.String("output", "", "path to generated code or listing")
	format := flags.String("format", "json", "output format: json, text or arm64")
	if err := flags.Parse(args); err != nil {
		return compileOptions{}, err
	}
	if flags.NArg() != 0 {
		return compileOptions{}, fmt.Errorf("provide -code FILE with optional -output FILE and -format json|text|arm64; see --help")
	}
	if *code == "" {
		return compileOptions{}, fmt.Errorf("code path must not be empty")
	}
	if *output != "" && filepath.Clean(*output) == "." {
		return compileOptions{}, fmt.Errorf("output path must name a file")
	}
	if *format != "json" && *format != "text" && *format != "arm64" {
		return compileOptions{}, fmt.Errorf("format must be json, text or arm64")
	}
	return compileOptions{code: *code, output: *output, format: *format}, nil
}

func report(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintln(stderr, err)
	return 1
}
