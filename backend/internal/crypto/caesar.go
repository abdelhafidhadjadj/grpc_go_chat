package crypto

type CaesarCipher struct {
	shift int
}

// NewCaesarCipher creates a new Caesar cipher with the given shift
func NewCaesarCipher(shift int) *CaesarCipher {
	return &CaesarCipher{shift: shift}
}

// Encrypt encrypts a message using Caesar cipher
func (c *CaesarCipher) Encrypt(message string) string {
	result := ""
	for _, char := range message {
		if char >= 'a' && char <= 'z' {
			result += string((char-'a'+rune(c.shift))%26 + 'a')
		} else if char >= 'A' && char <= 'Z' {
			result += string((char-'A'+rune(c.shift))%26 + 'A')
		} else {
			result += string(char)
		}
	}
	return result
}

// Decrypt decrypts a Caesar cipher message
func (c *CaesarCipher) Decrypt(message string) string {
	result := ""
	shift := 26 - c.shift
	for _, char := range message {
		if char >= 'a' && char <= 'z' {
			result += string((char-'a'+rune(shift))%26 + 'a')
		} else if char >= 'A' && char <= 'Z' {
			result += string((char-'A'+rune(shift))%26 + 'A')
		} else {
			result += string(char)
		}
	}
	return result
}
