package rsapkcs1v15

import (
	"testing"

	"github.com/pkg/errors"
)

func TestSignVerifyRoundTrip(t *testing.T) {
	priv, err := GenerateKey(RSAKeyBitsMin)
	if err != nil {
		t.Fatalf("GenerateKey() error: %v", err)
	}

	message := []byte("hello blockchain")
	signature, err := SignSHA1(priv, message)
	if err != nil {
		t.Fatalf("SignSHA1() error: %v", err)
	}

	if err := VerifySHA1(&priv.PublicKey, message, signature); err != nil {
		t.Fatalf("VerifySHA1() error: %v", err)
	}
}

func TestVerifyRejectsModifiedMessage(t *testing.T) {
	priv, err := GenerateKey(RSAKeyBitsMin)
	if err != nil {
		t.Fatalf("GenerateKey() error: %v", err)
	}

	signature, err := SignSHA1(priv, []byte("message"))
	if err != nil {
		t.Fatalf("SignSHA1() error: %v", err)
	}

	err = VerifySHA1(&priv.PublicKey, []byte("message!"), signature)
	if !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("VerifySHA1() error = %v, want ErrInvalidSignature", err)
	}
}
