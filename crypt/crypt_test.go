package crypt_test

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jordanbrauer/hex/crypt"
	hexerrors "github.com/jordanbrauer/hex/errors"
)

func mustGenerateKey(t *testing.T, id string) string {
	t.Helper()

	raw, err := crypt.GenerateKey(id)
	if err != nil {
		t.Fatalf("GenerateKey(%q): %v", id, err)
	}

	return raw
}

func mustParseKey(t *testing.T, raw string) crypt.Key {
	t.Helper()

	key, err := crypt.ParseKey(raw)
	if err != nil {
		t.Fatalf("ParseKey(%q): %v", raw, err)
	}

	return key
}

func mustKeyring(t *testing.T, current string, previous ...string) *crypt.Keyring {
	t.Helper()

	ring, err := crypt.ParseKeyring(current, previous...)
	if err != nil {
		t.Fatalf("ParseKeyring: %v", err)
	}

	return ring
}

func keyMaterial(t *testing.T, raw string) []byte {
	t.Helper()

	_, encoded, ok := strings.Cut(raw, ":")
	if !ok {
		t.Fatalf("key %q has no separator", raw)
	}

	material, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode key material: %v", err)
	}

	return material
}

func TestGenerateKey_produces32ByteBase64URLKeys(t *testing.T) {
	first := mustGenerateKey(t, crypt.DefaultKeyID)
	second := mustGenerateKey(t, crypt.DefaultKeyID)

	if first == second {
		t.Fatal("GenerateKey returned identical keys twice")
	}

	for _, raw := range []string{first, second} {
		id, encoded, ok := strings.Cut(raw, ":")
		if !ok || id != crypt.DefaultKeyID {
			t.Fatalf("key %q id = %q, want %q", raw, id, crypt.DefaultKeyID)
		}

		if strings.Contains(encoded, "=") {
			t.Errorf("key %q uses padded base64, want raw base64url", raw)
		}

		material, err := base64.RawURLEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatalf("decode %q: %v", raw, err)
		}

		if len(material) != crypt.KeySize {
			t.Errorf("key length = %d bytes, want %d", len(material), crypt.KeySize)
		}

		key, err := crypt.ParseKey(raw)
		if err != nil {
			t.Fatalf("ParseKey(%q): %v", raw, err)
		}

		if key.ID() != id {
			t.Errorf("Key.ID() = %q, want %q", key.ID(), id)
		}
	}
}

func TestParseKey_rejectsMalformedConfiguredKeys(t *testing.T) {
	valid := mustGenerateKey(t, "v1")
	_, validEncoded, _ := strings.Cut(valid, ":")

	short := base64.RawURLEncoding.EncodeToString(make([]byte, crypt.KeySize-1))
	long := base64.RawURLEncoding.EncodeToString(make([]byte, crypt.KeySize+1))

	cases := map[string]string{
		"empty":             "",
		"missing separator": validEncoded,
		"empty id":          ":" + validEncoded,
		"bad id start":      "-v1:" + validEncoded,
		"bad id char":       "v 1:" + validEncoded,
		"long id":           strings.Repeat("v", 65) + ":" + validEncoded,
		"invalid base64":    "v1:super-secret-!",
		"padded base64":     "v1:" + validEncoded + "=",
		"short key":         "v1:" + short,
		"long key":          "v1:" + long,
		"empty material":    "v1:",
	}

	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := crypt.ParseKey(raw)
			if !errors.Is(err, crypt.ErrInvalidKey) {
				t.Fatalf("ParseKey(%q) error = %v, want ErrInvalidKey", raw, err)
			}

			if hexerrors.CodeOf(err) != "crypt.invalid_key" {
				t.Errorf("error code = %q, want crypt.invalid_key", hexerrors.CodeOf(err))
			}

			if raw != "" && strings.Contains(err.Error(), raw) {
				t.Errorf("error leaked configured key %q: %v", raw, err)
			}

			if raw != "" && strings.Contains(err.Error(), "super-secret") {
				t.Errorf("error leaked invalid key fragment: %v", err)
			}
		})
	}
}

func TestNewKey_copiesMaterialAndValidatesSize(t *testing.T) {
	material := bytes.Repeat([]byte{0x42}, crypt.KeySize)
	key, err := crypt.NewKey("v9", material)
	if err != nil {
		t.Fatalf("NewKey: %v", err)
	}

	material[0] = 0x00 // mutate caller copy after construction

	ring, err := crypt.NewKeyring(key)
	if err != nil {
		t.Fatalf("NewKeyring: %v", err)
	}

	encrypted, err := ring.EncryptString("copy-check")
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	original := bytes.Repeat([]byte{0x42}, crypt.KeySize)
	originalKey, err := crypt.NewKey("v9", original)
	if err != nil {
		t.Fatalf("NewKey(original): %v", err)
	}

	originalRing, err := crypt.NewKeyring(originalKey)
	if err != nil {
		t.Fatalf("NewKeyring(original): %v", err)
	}

	plaintext, err := originalRing.DecryptString(encrypted)
	if err != nil {
		t.Fatalf("DecryptString with original key: %v", err)
	}

	if plaintext != "copy-check" {
		t.Errorf("plaintext = %q, want copy-check", plaintext)
	}

	for _, size := range []int{0, 16, crypt.KeySize - 1, crypt.KeySize + 1} {
		if _, err := crypt.NewKey("v1", make([]byte, size)); !errors.Is(err, crypt.ErrInvalidKey) {
			t.Errorf("NewKey with %d bytes error = %v, want ErrInvalidKey", size, err)
		}
	}

	if _, err := crypt.NewKey("bad id", make([]byte, crypt.KeySize)); !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("NewKey with bad id error = %v, want ErrInvalidKey", err)
	}

	if _, err := crypt.GenerateKey(""); !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("GenerateKey(empty id) error = %v, want ErrInvalidKey", err)
	}
}

func TestKey_formattingNeverExposesRawMaterial(t *testing.T) {
	raw := mustGenerateKey(t, "v1")
	key := mustParseKey(t, raw)
	material := keyMaterial(t, raw)
	encoded := base64.RawURLEncoding.EncodeToString(material)
	hexMaterial := hex.EncodeToString(material)
	decimalMaterial := fmt.Sprintf("%d %d %d", material[0], material[1], material[2])

	representations := []string{
		key.String(),
		key.GoString(),
		fmt.Sprintf("%v", key),
		fmt.Sprintf("%+v", key),
		fmt.Sprintf("%#v", key),
		fmt.Sprintf("%s", key),
		fmt.Sprintf("%q", key),
		fmt.Sprintf("%x", key),
	}

	for _, rendered := range representations {
		if strings.Contains(rendered, encoded) || strings.Contains(rendered, hexMaterial) ||
			strings.Contains(rendered, decimalMaterial) || strings.Contains(rendered, fmt.Sprintf("0x%02x", material[0])) {
			t.Errorf("key formatting leaked material: %q", rendered)
		}

		if !strings.Contains(rendered, "redacted") {
			t.Errorf("key formatting = %q, want redacted marker", rendered)
		}

		if !strings.Contains(rendered, "v1") {
			t.Errorf("key formatting = %q, want key id", rendered)
		}
	}

	var zero crypt.Key
	if got := zero.ID(); got != "" {
		t.Errorf("zero Key.ID() = %q, want empty", got)
	}

	if rendered := fmt.Sprintf("%v", zero); strings.Contains(rendered, "=") {
		t.Errorf("zero key formatting looks like material: %q", rendered)
	}
}

func TestKeyring_constructionValidationAndIDs(t *testing.T) {
	current := mustParseKey(t, mustGenerateKey(t, "v2"))
	previous1 := mustParseKey(t, mustGenerateKey(t, "v1"))
	previous2 := mustParseKey(t, mustGenerateKey(t, "v0"))

	ring, err := crypt.NewKeyring(current, previous2, previous1)
	if err != nil {
		t.Fatalf("NewKeyring: %v", err)
	}

	if got := ring.CurrentKeyID(); got != "v2" {
		t.Errorf("CurrentKeyID = %q, want v2", got)
	}

	if got, want := ring.KeyIDs(), []string{"v2", "v0", "v1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("KeyIDs = %v, want %v", got, want)
	}

	if _, err := crypt.NewKeyring(current, current); !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("duplicate key id error = %v, want ErrInvalidKey", err)
	}

	if _, err := crypt.NewKeyring(crypt.Key{}, previous1); !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("zero current key error = %v, want ErrInvalidKey", err)
	}

	if _, err := crypt.ParseKeyring(""); !errors.Is(err, crypt.ErrMissingKey) {
		t.Errorf("ParseKeyring(empty) error = %v, want ErrMissingKey", err)
	}

	if _, err := crypt.ParseKeyring(mustGenerateKey(t, "v1"), "not-a-key"); !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("ParseKeyring(bad previous) error = %v, want ErrInvalidKey", err)
	}

	var nilRing *crypt.Keyring

	if got := nilRing.CurrentKeyID(); got != "" {
		t.Errorf("nil CurrentKeyID = %q, want empty", got)
	}

	if got := nilRing.KeyIDs(); got != nil {
		t.Errorf("nil KeyIDs = %v, want nil", got)
	}

	if _, err := nilRing.Encrypt([]byte("x")); !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("nil Encrypt error = %v, want ErrInvalidKey", err)
	}

	if _, err := nilRing.Decrypt([]byte("x")); !errors.Is(err, crypt.ErrInvalidKey) {
		t.Errorf("nil Decrypt error = %v, want ErrInvalidKey", err)
	}
}

func TestKeyring_roundTripsBytesAndString(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v1"))

	plaintext := []byte{0x00, 0x01, 0x02, 0xff, 'h', 'e', 'x'}

	ciphertext, err := ring.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	got, err := ring.Decrypt(ciphertext)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}

	if !bytes.Equal(got, plaintext) {
		t.Errorf("plaintext = %v, want %v", got, plaintext)
	}

	stringCiphertext, err := ring.EncryptString("hello, hex")
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	stringPlaintext, err := ring.DecryptString(stringCiphertext)
	if err != nil {
		t.Fatalf("DecryptString: %v", err)
	}

	if stringPlaintext != "hello, hex" {
		t.Errorf("plaintext = %q, want hello, hex", stringPlaintext)
	}

	emptyCiphertext, err := ring.EncryptString("", crypt.WithContext("session-42"))
	if err != nil {
		t.Fatalf("EncryptString(empty): %v", err)
	}

	emptyPlaintext, err := ring.DecryptString(emptyCiphertext, crypt.WithContext("session-42"))
	if err != nil {
		t.Fatalf("DecryptString(empty): %v", err)
	}

	if emptyPlaintext != "" {
		t.Errorf("plaintext = %q, want empty", emptyPlaintext)
	}
}

func TestKeyring_roundTripsJSON(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v1"))

	type payload struct {
		Name  string `json:"name"`
		Admin bool   `json:"admin"`
		Tags  []int  `json:"tags"`
	}

	want := payload{Name: "Ada", Admin: true, Tags: []int{1, 2, 3}}

	ciphertext, err := ring.EncryptJSON(want, crypt.WithContext("user:ada"))
	if err != nil {
		t.Fatalf("EncryptJSON: %v", err)
	}

	var got payload
	if err := ring.DecryptJSON(ciphertext, &got, crypt.WithContext("user:ada")); err != nil {
		t.Fatalf("DecryptJSON: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("decoded = %+v, want %+v", got, want)
	}
}

func TestKeyring_contextBindingRejectsMismatch(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v1"))

	ciphertext, err := ring.EncryptString("bound", crypt.WithContext("user:1"))
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	wrongContexts := []crypt.Option{
		nil,
		crypt.WithContext("user:2"),
		crypt.WithContext(""),
		crypt.WithAAD([]byte("user:1\x00")),
	}

	for i, opt := range wrongContexts {
		_, err := ring.DecryptString(ciphertext, opt)
		if !errors.Is(err, crypt.ErrContextMismatch) {
			t.Errorf("case %d error = %v, want ErrContextMismatch", i, err)
		}

		if code := hexerrors.CodeOf(err); code != "crypt.context_mismatch" {
			t.Errorf("case %d code = %q, want crypt.context_mismatch", i, code)
		}
	}

	aad := []byte("tenant-a")
	option := crypt.WithAAD(aad)
	aad[0] = 'X' // option must snapshot the supplied slice

	encrypted, err := ring.EncryptString("snapshot", option)
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	if _, err := ring.DecryptString(encrypted, crypt.WithAAD([]byte("tenant-a"))); err != nil {
		t.Fatalf("DecryptString with snapshot context: %v", err)
	}
}

func TestKeyring_tamperAndMalformedPayloadErrors(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v1"))

	ciphertext, err := ring.EncryptString("integrity", crypt.WithContext("ctx"))
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	t.Run("flipped ciphertext byte", func(t *testing.T) {
		tampered := rewritePayload(t, ciphertext, func(payload []byte) {
			payload[len(payload)-1] ^= 0x01
		})

		_, err := ring.DecryptString(tampered, crypt.WithContext("ctx"))
		if !errors.Is(err, crypt.ErrTampered) {
			t.Fatalf("error = %v, want ErrTampered", err)
		}

		if code := hexerrors.CodeOf(err); code != "crypt.tampered" {
			t.Errorf("code = %q, want crypt.tampered", code)
		}
	})

	t.Run("flipped context tag", func(t *testing.T) {
		parts := strings.Split(ciphertext, ":")
		tag, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil {
			t.Fatalf("decode tag: %v", err)
		}

		tag[0] ^= 0x01
		parts[2] = base64.RawURLEncoding.EncodeToString(tag)
		tampered := strings.Join(parts, ":")

		_, err = ring.DecryptString(tampered, crypt.WithContext("ctx"))
		if !errors.Is(err, crypt.ErrTampered) {
			t.Fatalf("error = %v, want ErrTampered", err)
		}
	})

	t.Run("malformed envelopes", func(t *testing.T) {
		parts := strings.Split(ciphertext, ":")

		cases := map[string]string{
			"empty":           "",
			"missing parts":   parts[0] + ":" + parts[1],
			"bad version":     "hxc999:" + strings.Join(parts[1:], ":"),
			"bad key id":      parts[0] + ":bad id:" + strings.Join(parts[2:], ":"),
			"bad tag base64":  parts[0] + ":" + parts[1] + ":!!!:" + parts[3],
			"short tag":       parts[0] + ":" + parts[1] + ":" + base64.RawURLEncoding.EncodeToString([]byte{1}) + ":" + parts[3],
			"bad payload b64": parts[0] + ":" + parts[1] + ":" + parts[2] + ":!!!",
			"short payload":   parts[0] + ":" + parts[1] + ":" + parts[2] + ":" + base64.RawURLEncoding.EncodeToString(make([]byte, 12)),
			"extra separator": ciphertext + ":extra",
		}

		for name, malformed := range cases {
			t.Run(name, func(t *testing.T) {
				_, err := ring.DecryptString(malformed)
				if !errors.Is(err, crypt.ErrInvalidPayload) {
					t.Fatalf("error = %v, want ErrInvalidPayload", err)
				}

				if code := hexerrors.CodeOf(err); code != "crypt.invalid_payload" {
					t.Errorf("code = %q, want crypt.invalid_payload", code)
				}
			})
		}
	})

	t.Run("unknown key id", func(t *testing.T) {
		other := mustKeyring(t, mustGenerateKey(t, "v9"))

		encrypted, err := other.EncryptString("from v9")
		if err != nil {
			t.Fatalf("EncryptString: %v", err)
		}

		_, err = ring.DecryptString(encrypted)
		if !errors.Is(err, crypt.ErrUnknownKey) {
			t.Fatalf("error = %v, want ErrUnknownKey", err)
		}
	})
}

func TestKeyring_rotationDecryptsPreviousAndEncryptsCurrent(t *testing.T) {
	currentRaw := mustGenerateKey(t, "v2")
	previousRaw := mustGenerateKey(t, "v1")

	oldRing := mustKeyring(t, previousRaw)

	legacyCiphertext, err := oldRing.EncryptString("encrypted before rotation", crypt.WithContext("record:1"))
	if err != nil {
		t.Fatalf("old EncryptString: %v", err)
	}

	rotated := mustKeyring(t, currentRaw, previousRaw)

	plaintext, err := rotated.DecryptString(legacyCiphertext, crypt.WithContext("record:1"))
	if err != nil {
		t.Fatalf("rotated DecryptString: %v", err)
	}

	if plaintext != "encrypted before rotation" {
		t.Errorf("plaintext = %q, want encrypted before rotation", plaintext)
	}

	freshCiphertext, err := rotated.EncryptString("encrypted after rotation")
	if err != nil {
		t.Fatalf("rotated EncryptString: %v", err)
	}

	parts := strings.Split(freshCiphertext, ":")
	if len(parts) != 4 {
		t.Fatalf("ciphertext envelope has %d parts, want 4", len(parts))
	}

	if parts[0] != crypt.EnvelopeVersion {
		t.Errorf("envelope version = %q, want %q", parts[0], crypt.EnvelopeVersion)
	}

	if parts[1] != "v2" {
		t.Errorf("new ciphertext key id = %q, want v2 (current)", parts[1])
	}

	if _, err := oldRing.DecryptString(freshCiphertext); !errors.Is(err, crypt.ErrUnknownKey) {
		t.Errorf("retired ring decrypt error = %v, want ErrUnknownKey", err)
	}
}

func TestKeyring_ciphertextFormatIsStableAndVersioned(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v3"))

	ciphertext, err := ring.EncryptString("format", crypt.WithContext("ctx"))
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	parts := strings.Split(ciphertext, ":")
	if len(parts) != 4 {
		t.Fatalf("parts = %d, want 4 in %q", len(parts), ciphertext)
	}

	if parts[0] != "hxc1" {
		t.Errorf("version = %q, want hxc1", parts[0])
	}

	if parts[1] != "v3" {
		t.Errorf("key id = %q, want v3", parts[1])
	}

	tag, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(tag) != 16 {
		t.Errorf("context tag len = %d, err = %v, want 16 bytes", len(tag), err)
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}

	if len(payload) < 12+16+len("format") {
		t.Errorf("payload too short: %d bytes", len(payload))
	}

	if !strings.HasPrefix(ciphertext, "hxc1:v3:") {
		t.Errorf("ciphertext prefix = %q, want hxc1:v3:", ciphertext)
	}
}

func TestKeyring_usesUniqueRandomNonces(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v1"))
	seen := make(map[string]bool)

	for range 32 {
		ciphertext, err := ring.EncryptString("same plaintext")
		if err != nil {
			t.Fatalf("EncryptString: %v", err)
		}

		if seen[ciphertext] {
			t.Fatal("EncryptString returned identical ciphertext twice")
		}

		seen[ciphertext] = true

		parts := strings.Split(ciphertext, ":")
		payload, err := base64.RawURLEncoding.DecodeString(parts[3])
		if err != nil {
			t.Fatalf("decode payload: %v", err)
		}

		nonce := base64.RawURLEncoding.EncodeToString(payload[:12])
		if seen[nonce] {
			t.Fatal("Encrypt reused a nonce")
		}

		seen[nonce] = true
	}
}

func TestKeyring_jsonErrorsUseCanonicalErrors(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v1"))

	if _, err := ring.EncryptJSON(func() {}, nil); !errors.Is(err, crypt.ErrEncode) {
		t.Errorf("EncryptJSON(func) error = %v, want ErrEncode", err)
	}

	ciphertext, err := ring.EncryptString("{not-json")
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}

	var target map[string]any
	if err := ring.DecryptJSON(ciphertext, &target); !errors.Is(err, crypt.ErrInvalidPayload) {
		t.Errorf("DecryptJSON(invalid JSON) error = %v, want ErrInvalidPayload", err)
	}
}

func TestKeyring_keyringFormattingRedactsMaterial(t *testing.T) {
	current := mustGenerateKey(t, "v2")
	previous := mustGenerateKey(t, "v1")
	ring := mustKeyring(t, current, previous)

	currentB64 := strings.Split(current, ":")[1]
	previousB64 := strings.Split(previous, ":")[1]
	currentMaterial := keyMaterial(t, current)
	currentDecimal := fmt.Sprintf("%d %d %d", currentMaterial[0], currentMaterial[1], currentMaterial[2])
	currentFirstHex := fmt.Sprintf("0x%02x", currentMaterial[0])

	representations := []string{
		ring.String(),
		ring.GoString(),
		fmt.Sprintf("%v", ring),
		fmt.Sprintf("%#v", ring),
		fmt.Sprintf("%s", ring),
		fmt.Sprintf("%q", ring),
		fmt.Sprintf("%x", ring),
		fmt.Sprintf("%v", *ring),
		fmt.Sprintf("%+v", *ring),
		fmt.Sprintf("%#v", *ring),
		fmt.Sprintf("%s", *ring),
		fmt.Sprintf("%q", *ring),
		fmt.Sprintf("%x", *ring),
	}

	for _, rendered := range representations {
		if strings.Contains(rendered, currentB64) || strings.Contains(rendered, previousB64) ||
			strings.Contains(rendered, currentDecimal) || strings.Contains(rendered, currentFirstHex) {
			t.Errorf("keyring formatting leaked key material: %q", rendered)
		}

		if !strings.Contains(rendered, "v2") {
			t.Errorf("keyring formatting = %q, want current key id", rendered)
		}
	}

	var nilRing *crypt.Keyring
	if rendered := fmt.Sprintf("%v", nilRing); !strings.Contains(rendered, "nil") {
		t.Errorf("nil keyring formatting = %q, want nil marker", rendered)
	}
}

func TestKeyring_concurrentUseIsSafe(t *testing.T) {
	ring := mustKeyring(t, mustGenerateKey(t, "v2"), mustGenerateKey(t, "v1"))

	var wg sync.WaitGroup

	for range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range 16 {
				ciphertext, err := ring.EncryptString("concurrent", crypt.WithContext("ctx"))
				if err != nil {
					t.Errorf("EncryptString: %v", err)

					return
				}

				plaintext, err := ring.DecryptString(ciphertext, crypt.WithContext("ctx"))
				if err != nil {
					t.Errorf("DecryptString: %v", err)

					return
				}

				if plaintext != "concurrent" {
					t.Errorf("plaintext = %q, want concurrent", plaintext)

					return
				}
			}
		}()
	}

	wg.Wait()
}

func rewritePayload(t *testing.T, ciphertext string, mutate func([]byte)) string {
	t.Helper()

	parts := strings.Split(ciphertext, ":")
	payload, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}

	mutate(payload)
	parts[3] = base64.RawURLEncoding.EncodeToString(payload)

	return strings.Join(parts, ":")
}
