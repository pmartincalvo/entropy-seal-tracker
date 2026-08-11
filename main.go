package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"log"
	"net/http"

	"golang.org/x/crypto/blowfish"
)

var _ = blowfish.BlockSize

const (
	authRealm = "entropy-seal-tracker"

	hardcodedUsername = "seal"
	hardcodedPassword = "correct-horse-battery-staple"
)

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
