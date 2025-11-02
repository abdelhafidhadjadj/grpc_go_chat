package crypto

import (
	"math"
	"strings"
)

// TranspositionCipher implements columnar transposition cipher
type TranspositionCipher struct {
	Key int // Number of columns
}

// NewTranspositionCipher creates a new transposition cipher
func NewTranspositionCipher(key int) *TranspositionCipher {
	if key <= 0 {
		key = 3 // Default key
	}
	return &TranspositionCipher{Key: key}
}

// Encrypt encrypts the plaintext using columnar transposition
func (t *TranspositionCipher) Encrypt(plaintext string) string {
	// Remove spaces for encryption
	plaintext = strings.ReplaceAll(plaintext, " ", "")

	// Calculate number of rows needed
	numRows := int(math.Ceil(float64(len(plaintext)) / float64(t.Key)))

	// Create the grid
	grid := make([][]rune, numRows)
	for i := range grid {
		grid[i] = make([]rune, t.Key)
		// Fill with padding character
		for j := range grid[i] {
			grid[i][j] = 'X'
		}
	}

	// Fill the grid with plaintext
	index := 0
	for row := 0; row < numRows && index < len(plaintext); row++ {
		for col := 0; col < t.Key && index < len(plaintext); col++ {
			grid[row][col] = rune(plaintext[index])
			index++
		}
	}

	// Read column by column to create ciphertext
	var result strings.Builder
	for col := 0; col < t.Key; col++ {
		for row := 0; row < numRows; row++ {
			result.WriteRune(grid[row][col])
		}
	}

	return result.String()
}

// Decrypt decrypts the ciphertext using columnar transposition
func (t *TranspositionCipher) Decrypt(ciphertext string) string {
	numRows := len(ciphertext) / t.Key
	if len(ciphertext)%t.Key != 0 {
		numRows++
	}

	// Create the grid
	grid := make([][]rune, numRows)
	for i := range grid {
		grid[i] = make([]rune, t.Key)
	}

	// Fill the grid column by column
	index := 0
	for col := 0; col < t.Key && index < len(ciphertext); col++ {
		for row := 0; row < numRows && index < len(ciphertext); row++ {
			grid[row][col] = rune(ciphertext[index])
			index++
		}
	}

	// Read row by row to recover plaintext
	var result strings.Builder
	for row := 0; row < numRows; row++ {
		for col := 0; col < t.Key; col++ {
			if grid[row][col] != 'X' && grid[row][col] != 0 {
				result.WriteRune(grid[row][col])
			}
		}
	}

	return strings.TrimRight(result.String(), "X")
}
