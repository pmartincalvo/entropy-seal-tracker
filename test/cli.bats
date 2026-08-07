setup_file() {
    export BIN="$BATS_TEST_DIRNAME/../bin/entropy-seal-tracker"
    export BASE_URL="http://localhost:8080"
    export SERVER_LOG="$BATS_FILE_TMPDIR/server.log"

    "$BIN" >"$SERVER_LOG" 2>&1 3>&- &
    export SERVER_PID=$!

    local i
    for ((i = 0; i < 50; i++)); do
        curl -sf -o /dev/null "$BASE_URL/hello" && return 0
        kill -0 "$SERVER_PID" 2>/dev/null || { cat "$SERVER_LOG"; return 1; }
        sleep 0.1
    done
    cat "$SERVER_LOG"
    return 1
}

teardown_file() {
    kill "$SERVER_PID" 2>/dev/null || true
}

@test "GET /hello returns the greeting" {
    run curl -sf "$BASE_URL/hello"
    [ "$status" -eq 0 ]
    [ "$output" = "Hello world" ]
}
