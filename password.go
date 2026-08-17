package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	argon2Algorithm = "argon2id"

	argon2Memory      = 64 * 1024
	argon2Time        = 3
	argon2Parallelism = 4
	argon2SaltBytes   = 16
	argon2KeyBytes    = 32

	argon2MaxMemory = 1024 * 1024

	maxConcurrentHashes int64 = 4

	hashQueueTimeout = 5 * time.Second

	argon2LiveMemoryBudget = maxConcurrentHashes * argon2Memory * 1024
)

var errMalformedHash = errors.New("malformed password hash")
var errHasherBusy = errors.New("password hasher saturated")

var hashEncoding = base64.RawStdEncoding

type argon2Params struct {
	memory      uint32
	time        uint32
	parallelism uint8
	salt        []byte
	key         []byte
}

type passwordHasher struct {
	slots chan struct{}
}

func newPasswordHasher() *passwordHasher {
	return &passwordHasher{
		slots: make(chan struct{}, maxConcurrentHashes),
	}
}

func (h *passwordHasher) acquire(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, hashQueueTimeout)
	defer cancel()

	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", errHasherBusy, ctx.Err())
	}
}

func (h *passwordHasher) release() { <-h.slots }

func (h *passwordHasher) hash(ctx context.Context, password string) (string, error) {

	salt := make([]byte, argon2SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generating salt: %w", err)
	}

	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()

	key := argon2.IDKey([]byte(password), salt, argon2Time, argon2Memory, argon2Parallelism, argon2KeyBytes)

	params := argon2Params{
		memory:      argon2Memory,
		time:        argon2Time,
		parallelism: argon2Parallelism,
		salt:        salt,
		key:         key,
	}

	return params.encode(), nil
}

func (h *passwordHasher) verify(ctx context.Context, encoded, password string) (bool, error) {
	params, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}

	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer h.release()

	got := argon2.IDKey([]byte(password), params.salt, params.time, params.memory, params.parallelism, uint32(len(params.key)))

	return subtle.ConstantTimeCompare(got, params.key) == 1, nil
}

func (p argon2Params) encode() string {
	return fmt.Sprintf("$%s$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2Algorithm,
		argon2.Version,
		p.memory,
		p.time,
		p.parallelism,
		hashEncoding.EncodeToString(p.salt),
		hashEncoding.EncodeToString(p.key),
	)
}

func decodeHash(encoded string) (argon2Params, error) {

	fields := strings.Split(encoded, "$")
	if len(fields) != 6 || fields[0] != "" || fields[1] != argon2Algorithm {
		return argon2Params{}, errMalformedHash
	}

	var version int
	if _, err := fmt.Sscanf(fields[2], "v=%d", &version); err != nil {
		return argon2Params{}, errMalformedHash
	}
	if version != argon2.Version {
		return argon2Params{}, fmt.Errorf("%w: unsupported argon2 version %d", errMalformedHash, version)
	}

	var params argon2Params
	if _, err := fmt.Sscanf(fields[3], "m=%d,t=%d,p=%d", &params.memory, &params.time, &params.parallelism); err != nil {
		return argon2Params{}, errMalformedHash
	}
	if params.memory < 8 || params.memory > argon2MaxMemory || params.time < 1 || params.parallelism < 1 {
		return argon2Params{}, fmt.Errorf("%w: cost parameters out of range", errMalformedHash)
	}

	var err error
	if params.salt, err = hashEncoding.DecodeString(fields[4]); err != nil || len(params.salt) == 0 {
		return argon2Params{}, errMalformedHash
	}
	if params.key, err = hashEncoding.DecodeString(fields[5]); err != nil || len(params.key) < 16 {
		return argon2Params{}, errMalformedHash
	}

	return params, nil
}

func constantTimeStringEqual(got string, want string) bool {
	gotHash := sha256.Sum256([]byte(got))
	wantHash := sha256.Sum256([]byte(want))

	return subtle.ConstantTimeCompare(gotHash[:], wantHash[:]) == 1
}
