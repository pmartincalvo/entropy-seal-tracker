package main

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {

	params := argon2Params{
		memory:      argon2Memory,
		time:        argon2Time,
		parallelism: argon2Parallelism,
		salt:        bytes.Repeat([]byte{0xA5}, argon2SaltBytes),
		key:         bytes.Repeat([]byte{0x5A}, argon2KeyBytes),
	}

	decodedHash, err := decodeHash(params.encode())
	if err != nil {
		t.Fatalf("decodeHash(%q) returned error: %v", params.encode(), err)
	}

	if !reflect.DeepEqual(decodedHash, params) {
		t.Errorf("round trip = %+v, want %+v", decodedHash, params)
	}
}

func TestEncodeFormat(t *testing.T) {
	params := argon2Params{
		memory:      argon2Memory,
		time:        argon2Time,
		parallelism: argon2Parallelism,
		salt:        bytes.Repeat([]byte{0xA5}, argon2SaltBytes),
		key:         bytes.Repeat([]byte{0x5A}, argon2KeyBytes),
	}

	encoded := params.encode()

	expected := fmt.Sprintf("$%s$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2Algorithm,
		argon2.Version,
		argon2Memory,
		argon2Time,
		argon2Parallelism,
		hashEncoding.EncodeToString(bytes.Repeat([]byte{0xA5}, argon2SaltBytes)),
		hashEncoding.EncodeToString(bytes.Repeat([]byte{0x5A}, argon2KeyBytes)),
	)

	if encoded != expected {
		t.Fatalf("error encoding, got %s was expecting %s", encoded, expected)
	}
}

func TestDecodeHashRejectsMalformedInput(t *testing.T) {
	var (
		version = fmt.Sprintf("v=%d", argon2.Version)
		costs   = fmt.Sprintf("m=%d,t=%d,p=%d", argon2Memory, argon2Time, argon2Parallelism)
		salt    = hashEncoding.EncodeToString(bytes.Repeat([]byte{0xA5}, argon2SaltBytes))
		key     = hashEncoding.EncodeToString(bytes.Repeat([]byte{0x5A}, argon2KeyBytes))
	)

	// encoded assembles the five fields of a stored hash. Every case below is
	// the well-formed string with exactly one field corrupted.
	encoded := func(algorithm, version, costs, salt, key string) string {
		return fmt.Sprintf("$%s$%s$%s$%s$%s", algorithm, version, costs, salt, key)
	}

	wellFormed := encoded(argon2Algorithm, version, costs, salt, key)
	if _, err := decodeHash(wellFormed); err != nil {
		t.Fatalf("baseline hash %q should decode, got error: %v", wellFormed, err)
	}

	tests := []struct {
		name    string
		encoded string
	}{
		{"empty string", ""},
		{"no leading separator", strings.TrimPrefix(wellFormed, "$")},
		{"too few fields", fmt.Sprintf("$%s$%s$%s$%s", argon2Algorithm, version, costs, salt)},
		{"wrong algorithm", encoded("bcrypt", version, costs, salt, key)},
		{"unparsable version", encoded(argon2Algorithm, "v=x", costs, salt, key)},
		{"unsupported version", encoded(argon2Algorithm, "v=18", costs, salt, key)},
		{"unparsable cost parameters", encoded(argon2Algorithm, version, "m=lots", salt, key)},
		{"memory below floor", encoded(argon2Algorithm, version, "m=4,t=3,p=4", salt, key)},
		{"memory above ceiling", encoded(argon2Algorithm, version, fmt.Sprintf("m=%d,t=3,p=4", argon2MaxMemory+1), salt, key)},
		{"zero time", encoded(argon2Algorithm, version, "m=65536,t=0,p=4", salt, key)},
		{"zero parallelism", encoded(argon2Algorithm, version, "m=65536,t=3,p=0", salt, key)},
		{"salt is not base64", encoded(argon2Algorithm, version, costs, "not!base64", key)},
		{"empty salt", encoded(argon2Algorithm, version, costs, "", key)},
		{"key is not base64", encoded(argon2Algorithm, version, costs, salt, "not!base64")},
		{"key too short", encoded(argon2Algorithm, version, costs, salt, hashEncoding.EncodeToString(bytes.Repeat([]byte{0x5A}, 15)))},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeHash(test.encoded)
			if !errors.Is(err, errMalformedHash) {
				t.Errorf("decodeHash(%q) error = %v, want %v", test.encoded, err, errMalformedHash)
			}
		})
	}
}

func TestHashThenVerify(t *testing.T) {

	hasher := newPasswordHasher()

	ctx := t.Context()

	thePassword := "123456"
	invalidPassword := "utterGibberish"

	hashedPassword, _ := hasher.hash(ctx, thePassword)

	validOneIsValid, _ := hasher.verify(ctx, hashedPassword, thePassword)

	invalidOneIsValid, _ := hasher.verify(ctx, hashedPassword, invalidPassword)

	if !validOneIsValid {
		t.Errorf("%s does not verify with %s", hashedPassword, thePassword)
	}

	if invalidOneIsValid {
		t.Errorf("%s verified correctly against %s, it shouldn't", invalidPassword, hashedPassword)
	}
}

func TestHashUsesAFreshSalt(t *testing.T) {
	hasher := newPasswordHasher()

	ctx := t.Context()

	thePassword := "123456"

	hashedPassword, _ := hasher.hash(ctx, thePassword)

	secondRun, _ := hasher.hash(ctx, thePassword)

	if hashedPassword == secondRun {
		t.Fatalf("hashing %s twice printed the same argon string twice: %v and %v", thePassword, hashedPassword, secondRun)
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	hasher := newPasswordHasher()
	ctx := t.Context()
	thePassword := "123456"
	hashedPassword, _ := hasher.hash(ctx, thePassword)

	// intentionally botch the encoded hash
	hashedPassword = "LOL" + hashedPassword[3:]

	verifyResult, err := hasher.verify(ctx, hashedPassword, thePassword)

	if verifyResult {
		t.Fatalf("Modified encoded hash %s should not verify original password %s", hashedPassword, thePassword)
	}

	if !errors.Is(err, errMalformedHash) {
		t.Fatalf("Verify should returned malformed hash error for string %s when verifying for %s", hashedPassword, thePassword)
	}
}
