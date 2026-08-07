setup() {
    BIN="$BATS_TEST_DIRNAME/../bin/entropy-seal-tracker"
}

@test "prints the greeting" {
    run "$BIN"
    [ "$status" -eq 0 ]
    [ "$output" = "Hello world" ]
}
