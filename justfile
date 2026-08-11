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

# run the black-box tests against the compiled binary
test: build
    {{bats}} test/
