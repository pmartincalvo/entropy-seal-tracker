bin := "bin/entropy-seal-tracker"
bats := "./third_party/bats/bin/bats"

# list the available recipes
default:
    @just --list

# compile the binary into bin/
build:
    go build -o {{bin}} .

check-deps:
    go mod tidy -diff

test-unit:
    go test ./...

# run the black-box tests against the compiled binary
test-e2e: build
    {{bats}} test/

test: test-unit test-e2e