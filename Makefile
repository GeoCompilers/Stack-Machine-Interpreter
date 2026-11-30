GO ?= go
NODE ?= node
GOFLAGS ?=
FORMAT ?= json
REFERENCE_JS ?=

override SOURCE := $(value SOURCE)
override AST := $(value AST)
override CODE := $(value CODE)
override INPUT := $(value INPUT)
override OUTPUT := $(value OUTPUT)
export SOURCE AST CODE INPUT OUTPUT FORMAT REFERENCE_JS

.PHONY: help test test-cases test-fixtures test-reference test-functions-reference test-workflow build build-compiler build-interpreter ast run compile run-sm reference-js

help:
	@echo 'make ast SOURCE=program.l0 [AST=program.json] - source -> reference -> JSON AST'
	@echo 'make run SOURCE=program.l0 INPUT=input.txt [OUTPUT=result.txt] - source -> reference -> interpreter'
	@echo 'make run AST=program.json INPUT=input.txt [OUTPUT=result.txt] - execute an existing AST'
	@echo 'make compile AST=program.json [CODE=code.json] - AST -> our compiler -> SM instructions'
	@echo 'make compile AST=program.json FORMAT=text [CODE=listing.txt] - show instructions and stack depths'
	@echo 'make run-sm AST=program.json INPUT=input.txt [OUTPUT=result.txt] - AST -> our compiler -> SM execution'
	@echo 'compile and run-sm also accept SOURCE=program.l0 instead of AST, using the reference parser'
	@echo 'The pinned web parser downloads automatically on first source run'
	@echo 'REFERENCE_JS=/path/to/L0.js selects a custom web bundle'
	@echo 'make reference-js - re-download the pinned web bundle to REFERENCE_JS'
	@echo 'make build-interpreter - build interpreter.exe'
	@echo 'make build-compiler - build compiler.exe (JSON AST -> SM instructions)'
	@echo 'make build - build the independent SM interpreter main.exe'
	@echo 'make test - run Go tests; make test-workflow - test the source/AST workflow offline'
	@echo 'make test-cases / make test-fixtures - validate saved test data'
	@echo 'make test-reference - check fixtures and the current functions corpus against the pinned bundle'
	@echo 'make test-functions-reference - check the current AST interpreter reference corpus'

test:
	$(GO) test $(GOFLAGS) -count=1 -timeout=120s ./...

test-workflow: build-interpreter build-compiler build
	$(NODE) --test scripts/*.test.cjs

test-cases:
	$(GO) test $(GOFLAGS) -count=1 ./tests -run "^TestFixtures$$"

test-fixtures:
	$(NODE) scripts/fixture-files.cjs --check

test-reference: test-fixtures test-functions-reference

build:
	@$(GO) build $(GOFLAGS) -o main.exe ./cmd/sm

build-compiler:
	@$(GO) build $(GOFLAGS) -o compiler.exe ./cmd/compiler

build-interpreter:
	@$(GO) build $(GOFLAGS) -o interpreter.exe ./cmd/interpreter

ast:
	@$(NODE) scripts/reference-ast.cjs ast

run: build-interpreter
	@$(NODE) scripts/reference-ast.cjs run

compile: build-compiler
	@$(NODE) scripts/reference-ast.cjs compile

run-sm: build-compiler build
	@$(NODE) scripts/reference-ast.cjs run-sm

reference-js:
	@$(NODE) scripts/reference-ast.cjs reference-js

test-functions-reference:
	$(NODE) scripts/check-reference.cjs --check "$(REFERENCE_JS)"
