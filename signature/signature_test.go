package signature

import (
	"testing"

	"github.com/pkg/errors"

	"lab3_blockchain/rsapkcs1v15"
)

func TestSignDataAndVerifySignature(t *testing.T) {
	t.Log("Generating RSA key pair for signature wrapper test")
	privateKey, err := rsapkcs1v15.GenerateKey(rsapkcs1v15.RSAKeyBitsMin)
	if err != nil {
		t.Fatalf("GenerateKey() error: %v", err)
	}

	message := []byte("signature-wrapper-message")
	t.Log("Signing message through the Signature wrapper")
	signedValue, err := SignData(privateKey, message)
	if err != nil {
		t.Fatalf("SignData() error: %v", err)
	}

	t.Log("Verifying signature through the Signature wrapper")
	if err := VerifySignature(&privateKey.PublicKey, message, signedValue); err != nil {
		t.Fatalf("VerifySignature() error: %v", err)
	}
}

func TestVerifySignatureRejectsInvalidMessage(t *testing.T) {
	t.Log("Generating RSA key pair for invalid verification test")
	privateKey, err := rsapkcs1v15.GenerateKey(rsapkcs1v15.RSAKeyBitsMin)
	if err != nil {
		t.Fatalf("GenerateKey() error: %v", err)
	}

	signedValue, err := SignData(privateKey, []byte("message"))
	if err != nil {
		t.Fatalf("SignData() error: %v", err)
	}

	t.Log("Verifying the signature against a different message")
	err = VerifySignature(&privateKey.PublicKey, []byte("message!"), signedValue)
	if !errors.Is(err, rsapkcs1v15.ErrInvalidSignature) {
		t.Fatalf("VerifySignature() error = %v, want ErrInvalidSignature", err)
	}
}
