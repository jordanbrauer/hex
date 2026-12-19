package hash_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/hash"
)

func TestHashPassword_roundTrip(t *testing.T) {
	pw := "correcthorsebatterystaple"

	encoded, err := hash.HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if !strings.HasPrefix(encoded, "$argon2id$") {
		t.Errorf("encoded = %q, want $argon2id$ prefix", encoded)
	}

	if err := hash.VerifyPassword(pw, encoded); err != nil {
		t.Errorf("VerifyPassword(correct) = %v, want nil", err)
	}
}

func TestVerifyPassword_wrongReturnsMismatch(t *testing.T) {
	encoded, _ := hash.HashPassword("s3cret")

	err := hash.VerifyPassword("wrong", encoded)
	if !errors.Is(err, hash.ErrMismatch) {
		t.Errorf("VerifyPassword(wrong) = %v, want ErrMismatch", err)
	}
}

func TestHashPassword_producesDifferentHashesEachTime(t *testing.T) {
	// Same password + different salt (random) → different encoded string.
	a, _ := hash.HashPassword("same-password")
	b, _ := hash.HashPassword("same-password")

	if a == b {
		t.Errorf("HashPassword returned identical strings for same input; salt not random?")
	}

	// Both still verify.
	if err := hash.VerifyPassword("same-password", a); err != nil {
		t.Errorf("a: %v", err)
	}

	if err := hash.VerifyPassword("same-password", b); err != nil {
		t.Errorf("b: %v", err)
	}
}

func TestHashPassword_emptyRejected(t *testing.T) {
	if _, err := hash.HashPassword(""); err == nil {
		t.Errorf("empty password did not error")
	}
}

func TestVerifyPassword_emptyRejected(t *testing.T) {
	if err := hash.VerifyPassword("", "encoded"); err == nil {
		t.Errorf("empty password did not error")
	}

	if err := hash.VerifyPassword("pw", ""); err == nil {
		t.Errorf("empty encoded did not error")
	}
}

func TestVerifyPassword_malformedRejected(t *testing.T) {
	tests := []string{
		"not-a-hash",
		"$bcrypt$blah",
		"$argon2id$",
		"$argon2id$v=x$m=y,t=z,p=q$salt$key",
	}

	for _, e := range tests {
		if err := hash.VerifyPassword("pw", e); err == nil {
			t.Errorf("VerifyPassword(%q) = nil, want error", e)
		}
	}
}

// -- HMAC ------------------------------------------------------------------

func TestHMACSHA256_stableAndVerify(t *testing.T) {
	key := []byte("shhh")
	msg := []byte("hello")

	a := hash.HMACSHA256(key, msg)
	b := hash.HMACSHA256(key, msg)

	if a != b {
		t.Errorf("HMAC-SHA256 not deterministic: %q vs %q", a, b)
	}

	if !hash.VerifyHMACSHA256(key, msg, a) {
		t.Errorf("VerifyHMACSHA256(correct) = false")
	}
}

func TestHMACSHA256_verifyRejectsWrong(t *testing.T) {
	key := []byte("shhh")

	if hash.VerifyHMACSHA256(key, []byte("hello"), hash.HMACSHA256(key, []byte("goodbye"))) {
		t.Errorf("verify accepted MAC for wrong message")
	}

	if hash.VerifyHMACSHA256([]byte("other"), []byte("hello"), hash.HMACSHA256(key, []byte("hello"))) {
		t.Errorf("verify accepted MAC computed under different key")
	}
}

func TestHMACSHA512_roundTrip(t *testing.T) {
	key := []byte("shhh")
	msg := []byte("hello")

	m := hash.HMACSHA512(key, msg)
	if !hash.VerifyHMACSHA512(key, msg, m) {
		t.Errorf("HMAC-SHA512 verify failed")
	}
}

func TestVerifyHMAC_malformedMACReturnsFalse(t *testing.T) {
	if hash.VerifyHMACSHA256([]byte("k"), []byte("m"), "not hex") {
		t.Errorf("verify accepted malformed hex MAC")
	}
}

func TestHashPasswordWith_customParamsRoundTrip(t *testing.T) {
	p := hash.DefaultArgon2Params()
	p.Memory = 8 * 1024
	p.Time = 1
	p.SaltLength = 24
	p.KeyLength = 64

	encoded, err := hash.HashPasswordWith("s3cret", p)
	if err != nil {
		t.Fatalf("HashPasswordWith: %v", err)
	}

	// Custom params must be embedded in the PHC string so VerifyPassword
	// (which reads them back out) round-trips without knowing p.
	if !strings.Contains(encoded, "m=8192,t=1,p=1") {
		t.Errorf("encoded = %q, want embedded m=8192,t=1,p=1", encoded)
	}

	if err := hash.VerifyPassword("s3cret", encoded); err != nil {
		t.Errorf("VerifyPassword(custom params) = %v, want nil", err)
	}
}

func TestHashPasswordWith_rejectsInvalidParams(t *testing.T) {
	valid := hash.DefaultArgon2Params()

	cases := map[string]hash.Argon2Params{
		"zero memory":      func() hash.Argon2Params { p := valid; p.Memory = 0; return p }(),
		"zero time":        func() hash.Argon2Params { p := valid; p.Time = 0; return p }(),
		"zero parallelism": func() hash.Argon2Params { p := valid; p.Parallelism = 0; return p }(),
		"short salt":       func() hash.Argon2Params { p := valid; p.SaltLength = 4; return p }(),
		"short key":        func() hash.Argon2Params { p := valid; p.KeyLength = 8; return p }(),
		"huge memory":      func() hash.Argon2Params { p := valid; p.Memory = 300 * 1024; return p }(),
		"huge time":        func() hash.Argon2Params { p := valid; p.Time = 129; return p }(),
		"huge parallelism": func() hash.Argon2Params { p := valid; p.Parallelism = 65; return p }(),
	}

	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := hash.HashPasswordWith("s3cret", p); err == nil {
				t.Errorf("HashPasswordWith(%s) = nil error, want rejection", name)
			}
		})
	}
}

func TestDefaultArgon2Params_returnsFreshValueEachCall(t *testing.T) {
	// The defaults are a function, not a shared mutable var: dialling a
	// copy must never leak into another caller's defaults.
	p := hash.DefaultArgon2Params()
	p.Memory = 1

	if p.Memory != 1 {
		t.Fatalf("mutating the copy failed: Memory = %d", p.Memory)
	}

	if got := hash.DefaultArgon2Params(); got.Memory != 19*1024 {
		t.Errorf("DefaultArgon2Params().Memory = %d after mutating a copy, want %d", got.Memory, 19*1024)
	}
}

func TestValidatePasswordHash_acceptsWellFormedAndRejectsMalformed(t *testing.T) {
	encoded, err := hash.HashPassword("s3cret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if err := hash.ValidatePasswordHash(encoded); err != nil {
		t.Errorf("ValidatePasswordHash(valid) = %v, want nil", err)
	}

	valid := "$argon2id$v=19$m=19456,t=2,p=1$0534EI+BCS05j7Nkj7JpyQ$f8dhdX2m+5Rg2p5fA3YUoZQicc0JuqgvbZgKZ+/t7v4"
	for _, malformed := range []string{
		"",
		"not-a-hash",
		"$bcrypt$blah",
		"$argon2id$",
		"$argon2id$v=19$m=1,t=1,p=1$not-base64!$also-bad!",
		strings.Replace(valid, "$v=19$", "$v=99$", 1),
		strings.Replace(valid, "p=1$", "p=1x$", 1),
		strings.Replace(valid, "m=19456", "m=4294967295", 1),
		strings.Replace(valid, "t=2", "t=999", 1),
	} {
		if err := hash.ValidatePasswordHash(malformed); err == nil {
			t.Errorf("ValidatePasswordHash(%q) = nil, want error", malformed)
		}
	}
}
