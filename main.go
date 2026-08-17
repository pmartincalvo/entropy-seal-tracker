package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
)

const (
	authRealm = "entropy-seal-tracker"

	hardcodedUsername = "seal"
	hardcodedPassword = "correct-horse-battery-staple"
)

func runHashPassword(ctx context.Context) error {
	fmt.Fprintf(os.Stderr, "password: ")

	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return err
		}
		return errors.New("no password on stdin")
	}
	password := strings.TrimRight(scanner.Text(), "\r\n")

	if len(password) < 12 {
		return errors.New("password must be at least 12 characters")
	}

	encoded, err := newPasswordHasher().hash(ctx, password)
	if err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr)
	fmt.Println(encoded)

	return nil
}

func credentialsMatch(gotUser, gotPass, wantUser, wantPass string) bool {
	checksumFunction := sha256.Sum256
	gotUserHash := checksumFunction([]byte(gotUser))
	gotPassHash := checksumFunction([]byte(gotPass))
	wantUserhash := checksumFunction([]byte(wantUser))
	wantPassHash := checksumFunction([]byte(wantPass))

	userMatch := subtle.ConstantTimeCompare(gotUserHash[:], wantUserhash[:]) == 1
	passMatch := subtle.ConstantTimeCompare(gotPassHash[:], wantPassHash[:]) == 1

	return userMatch && passMatch
}

func requireBasicAuth(username string, password string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotUser, gotPass, ok := request.BasicAuth()
		if !ok || !credentialsMatch(gotUser, gotPass, username, password) {
			writer.Header().Set("WWW-Authenticate", `Basic realm="`+authRealm+`", charset="UTF-8"`)
			http.Error(writer, "Unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(writer, request)
	})
}

func helloHandler(writer http.ResponseWriter, request *http.Request) {

	message := []byte("Hello world")
	_, err := writer.Write(message)
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	mux := http.NewServeMux()
	mux.Handle("/hello", requireBasicAuth(hardcodedUsername, hardcodedPassword, http.HandlerFunc(helloHandler)))

	err := http.ListenAndServe("localhost:8080", mux)
	log.Fatal(err)
}
