package signature

import (
	"encoding/hex"

	"github.com/pkg/errors"

	"lab3_blockchain/rsapkcs1v15"
)

// Signature stores a serialized signature value.
type Signature struct {
	ValueHex string `json:"valueHex"`
}

// SignData signs message with the provided private key.
func SignData(privateKey *rsapkcs1v15.PrivateKey, message []byte) (Signature, error) {
	signatureBytes, err := rsapkcs1v15.SignSHA1(privateKey, message)
	if err != nil {
		return Signature{}, errors.Wrap(err, "sign sha1")
	}

	return Signature{
		ValueHex: hex.EncodeToString(signatureBytes),
	}, nil
}

// VerifySignature verifies message against the provided public key and signature.
func VerifySignature(publicKey *rsapkcs1v15.PublicKey, message []byte, signature Signature) error {
	signatureBytes, err := hex.DecodeString(signature.ValueHex)
	if err != nil {
		return errors.Wrap(err, "decode signature")
	}

	if err := rsapkcs1v15.VerifySHA1(publicKey, message, signatureBytes); err != nil {
		return errors.Wrap(err, "verify sha1 signature")
	}

	return nil
}
