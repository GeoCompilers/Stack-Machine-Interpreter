GO ?= go
NODE ?= node
DOCKER ?= docker
GOFLAGS ?=
FORMAT ?= json
REFERENCE ?= web
REFERENCE_IMAGE ?= dboulytchev/pl-platforms@sha256:14acc7b02e71c0a9c69e4bfe9a0aed57e8e2e7e3c0bc6b75131cd489fd66e1dd
REFERENCE_PLATFORM ?= linux/amd64
REFERENCE_JS ?=

override SOURCE := $(value SOURCE)
override AST := $(value AST)
override CODE := $(value CODE)
override INPUT := $(value INPUT)
override OUTPUT := $(value OUTPUT)
export SOURCE AST CODE INPUT OUTPUT FORMAT REFERENCE REFERENCE_IMAGE REFERENCE_PLATFORM REFERENCE_JS DOCKER

.PHONY: help test test-cases test-fixtures test-reference test-interpreter-reference test-sm-reference test-sexp-reference test-language-reference test-switch-sm-reference test-listing-reference test-functions-reference test-workflow build build-compiler build-interpreter ast run compile run-sm reference-js

help:
	@echo 'make ast SOURCE=program.l0 [AST=program.json] - source -> reference -> JSON AST'
	@echo 'make run SOURCE=program.l0 INPUT=input.txt [OUTPUT=result.txt] - source -> reference -> interpreter'
	@echo 'make run AST=program.json INPUT=input.txt [OUTPUT=result.txt] - execute an existing AST'
	@echo 'make compile AST=program.json [CODE=code.json] - AST -> our compiler -> SM instructions'
	@echo 'make compile AST=program.json FORMAT=text [CODE=listing.txt] - show instructions and stack depths'
	@echo 'make run-sm AST=program.json INPUT=input.txt [OUTPUT=result.txt] - AST -> our compiler -> SM execution'
	@echo 'compile and run-sm also accept SOURCE=program.l0 instead of AST, using the reference parser'
	@echo 'REFERENCE=web (default): pinned parser downloads automatically on first source run; REFERENCE=docker selects Docker'
	@echo 'REFERENCE_JS=/path/to/L0.js selects a custom web bundle'
	@echo 'make reference-js - re-download the pinned web bundle to REFERENCE_JS'
	@echo 'make build-interpreter - build interpreter.exe'
	@echo 'make build-compiler - build compiler.exe (JSON AST -> SM instructions)'
	@echo 'make build - build the independent SM interpreter main.exe'
	@echo 'make test - run Go tests; make test-workflow - test the source/AST workflow without Docker/network'
	@echo 'make test-cases / make test-fixtures - validate saved test data'
	@echo 'make test-reference - check switch SM, listing and functions corpora against their pinned bundles'
	@echo 'make test-functions-reference - check the current AST interpreter reference corpus'
	@echo 'make test-interpreter-reference REFERENCE_JS=/path/to/pinned/L0.js - check saved eval.html fixtures'
	@echo 'make test-sm-reference REFERENCE_JS=/path/to/pinned/L0.js - check saved sm.html fixtures'
	@echo 'make test-sexp-reference REFERENCE_JS=/path/to/pinned/L0.js - check S-expression fixtures'
	@echo 'make test-language-reference REFERENCE_JS=/path/to/pinned/L0.js - check switch, concatenation and input fixtures'
	@echo 'make test-switch-sm-reference REFERENCE_JS=/path/to/pinned/L0.js - check switch SM fixtures'
	@echo 'make test-listing-reference REFERENCE_JS=/path/to/pinned/L0.js - check saved listings and stack depths'

test:
	$(GO) test $(GOFLAGS) -count=1 -timeout=120s ./...

test-workflow: build-interpreter build-compiler build
	$(NODE) --test scripts/*.test.cjs

test-cases:
	$(GO) test $(GOFLAGS) -count=1 ./tests -run "^TestFixtures$$"

test-fixtures:
	$(NODE) scripts/fixture-files.cjs --check

test-reference: test-fixtures test-switch-sm-reference test-listing-reference test-functions-reference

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

test-interpreter-reference:
	$(NODE) scripts/check-reference.cjs --check interpreter "$(REFERENCE_JS)"

test-sm-reference:
	$(NODE) scripts/check-reference.cjs --check sm "$(REFERENCE_JS)"

test-sexp-reference:
	$(NODE) scripts/check-reference.cjs --check sexp "$(REFERENCE_JS)"

test-language-reference:
	$(NODE) scripts/check-reference.cjs --check language "$(REFERENCE_JS)"

test-switch-sm-reference:
	$(NODE) scripts/check-reference.cjs --check switch-sm "$(REFERENCE_JS)"

test-listing-reference:
	$(NODE) scripts/check-reference.cjs --check listing "$(REFERENCE_JS)"

test-functions-reference:
	$(NODE) scripts/check-reference.cjs --check functions "$(REFERENCE_JS)"
