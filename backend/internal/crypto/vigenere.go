package crypto

import (
	"strings"
)

// VigenereCipher implements the Vigenère cipher encryption algorithm
type VigenereCipher struct {
	Key string
}

// NewVigenereCipher creates a new Vigenère cipher with the given key
func NewVigenereCipher(key string) *VigenereCipher {
	// Convert key to uppercase for consistency
	return &VigenereCipher{Key: strings.ToUpper(key)}
}

// Encrypt encrypts the plaintext using Vigenère cipher
func (v *VigenereCipher) Encrypt(plaintext string) string {
	if v.Key == "" {
		return plaintext
	}

	var result strings.Builder
	keyIndex := 0

	for _, char := range plaintext {
		if char >= 'a' && char <= 'z' {
			// Lowercase letter
			shift := int(v.Key[keyIndex%len(v.Key)] - 'A')
			encrypted := ((int(char-'a') + shift) % 26)
			result.WriteRune(rune('a' + encrypted))
			keyIndex++
		} else if char >= 'A' && char <= 'Z' {
			// Uppercase letter
			shift := int(v.Key[keyIndex%len(v.Key)] - 'A')
			encrypted := ((int(char-'A') + shift) % 26)
			result.WriteRune(rune('A' + encrypted))
			keyIndex++
		} else {
			// Non-alphabetic character, leave as is
			result.WriteRune(char)
		}
	}

	return result.String()
}

// Decrypt decrypts the ciphertext using Vigenère cipher
func (v *VigenereCipher) Decrypt(ciphertext string) string {
	if v.Key == "" {
		return ciphertext
	}

	var result strings.Builder
	keyIndex := 0

	for _, char := range ciphertext {
		if char >= 'a' && char <= 'z' {
			// Lowercase letter
			shift := int(v.Key[keyIndex%len(v.Key)] - 'A')
			decrypted := ((int(char-'a') - shift + 26) % 26)
			result.WriteRune(rune('a' + decrypted))
			keyIndex++
		} else if char >= 'A' && char <= 'Z' {
			// Uppercase letter
			shift := int(v.Key[keyIndex%len(v.Key)] - 'A')
			decrypted := ((int(char-'A') - shift + 26) % 26)
			result.WriteRune(rune('A' + decrypted))
			keyIndex++
		} else {
			// Non-alphabetic character, leave as is
			result.WriteRune(char)
		}
	}

	return result.String()
}
