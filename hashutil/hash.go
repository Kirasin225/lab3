package hashutil

import (
	"crypto/sha1"
	"encoding/hex"
)

// SHA1Hex returns SHA-1 digest encoded as a lower-case hex string.
func SHA1Hex(input string) string {
	sum := sha1.Sum([]byte(input))
	return hex.EncodeToString(sum[:])
}
