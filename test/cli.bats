setup_file() {
    export BIN="$BATS_TEST_DIRNAME/../bin/entropy-seal-tracker"
    export BASE_URL="http://localhost:8080"
    export SERVER_LOG="$BATS_FILE_TMPDIR/server.log"
    export USERNAME="seal"
    export PASSWORD="correct-horse-battery-staple"

    "$BIN" >"$SERVER_LOG" 2>&1 3>&- &
    export SERVER_PID=$!

    local i
    for ((i = 0; i < 50; i++)); do
        curl -s -o /dev/null "$BASE_URL/hello" && return 0
        kill -0 "$SERVER_PID" 2>/dev/null || { cat "$SERVER_LOG"; return 1; }
        sleep 0.1
    done
    cat "$SERVER_LOG"
    return 1
}

teardown_file() {
    kill "$SERVER_PID" 2>/dev/null || true
}

@test "GET /hello with valid credentials returns the greeting" {
    run curl -sf -u "$USERNAME:$PASSWORD" "$BASE_URL/hello"
    [ "$status" -eq 0 ]
    [ "$output" = "Hello world" ]
}

@test "GET /hello without credentials is rejected" {
    run curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/hello"
    [ "$output" = "401" ]
}

@test "GET /hello without credentials advertises basic auth" {
    run curl -s -D - -o /dev/null "$BASE_URL/hello"
    [[ "${output,,}" == *'www-authenticate: basic realm="entropy-seal-tracker"'* ]]
}

@test "GET /hello with a wrong password is rejected" {
    run curl -s -o /dev/null -w '%{http_code}' -u "$USERNAME:clearly-wrong" "$BASE_URL/hello"
    [ "$output" = "401" ]
}

@test "GET /hello with a wrong username is rejected" {
    run curl -s -o /dev/null -w '%{http_code}' -u "clearly-wrong:$PASSWORD" "$BASE_URL/hello"
    [ "$output" = "401" ]
}