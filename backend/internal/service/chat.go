package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"chat-app/internal/crypto"
	"chat-app/internal/db"

	"github.com/google/uuid"
)

// ChatService handles chat business logic
type ChatService struct {
	db              *db.PostgresDB
	messageChannels map[string][]chan *MessageEvent
	mu              sync.RWMutex
	caesarCipher    *crypto.CaesarCipher
	vigenereCipher  *crypto.VigenereCipher
	transposition   *crypto.TranspositionCipher
}

// MessageEvent represents a message event for real-time updates
type MessageEvent struct {
	ID             string    `json:"id"`
	RoomID         string    `json:"room_id"`
	SenderID       string    `json:"sender_id"`
	SenderName     string    `json:"sender_name"`
	Content        string    `json:"content"`
	EncryptionType int       `json:"encryption_type"`
	EncryptionKey  string    `json:"encryption_key"`
	Timestamp      time.Time `json:"timestamp"`
	EventType      string    `json:"event_type"` // "message", "user_joined", "user_left"
}

// NewChatService creates a new chat service instance
func NewChatService(database *db.PostgresDB) *ChatService {
	return &ChatService{
		db:              database,
		messageChannels: make(map[string][]chan *MessageEvent),
		caesarCipher:    crypto.NewCaesarCipher(3),
		vigenereCipher:  crypto.NewVigenereCipher("DEFAULT"),
		transposition:   crypto.NewTranspositionCipher(4),
	}
}

// CreateUser creates a new user in the system
func (s *ChatService) CreateUser(ctx context.Context, username string) (*db.User, error) {
	user := &db.User{
		ID:        uuid.New().String(),
		Username:  username,
		CreatedAt: time.Now(),
	}

	if err := s.db.CreateUser(user); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	// Join default room
	if err := s.JoinRoom(ctx, user.ID, "default-room"); err != nil {
		// Log error but don't fail user creation
		fmt.Printf("Warning: failed to join default room: %v\n", err)
	}

	return user, nil
}

// CreateRoom creates a new chat room
func (s *ChatService) CreateRoom(ctx context.Context, name string) (*db.Room, error) {
	room := &db.Room{
		ID:        uuid.New().String(),
		Name:      name,
		CreatedAt: time.Now(),
	}

	if err := s.db.CreateRoom(room); err != nil {
		return nil, fmt.Errorf("failed to create room: %w", err)
	}

	return room, nil
}

// JoinRoom adds a user to a room
func (s *ChatService) JoinRoom(ctx context.Context, userID, roomID string) error {
	if err := s.db.JoinRoom(roomID, userID); err != nil {
		return fmt.Errorf("failed to join room: %w", err)
	}

	// Broadcast user joined event
	s.broadcastEvent(&MessageEvent{
		ID:        uuid.New().String(),
		RoomID:    roomID,
		SenderID:  userID,
		EventType: "user_joined",
		Timestamp: time.Now(),
	})

	return nil
}

// SendMessage sends an encrypted message to a room
func (s *ChatService) SendMessage(ctx context.Context, senderID, roomID, content string, encType int, encKey string) (*db.Message, error) {
	// Validate sender is member of room
	members, err := s.db.GetRoomMembers(roomID)
	if err != nil {
		return nil, fmt.Errorf("failed to verify room membership: %w", err)
	}

	isMember := false
	for _, member := range members {
		if member.UserID == senderID {
			isMember = true
			break
		}
	}

	if !isMember {
		return nil, fmt.Errorf("sender is not a member of the room")
	}

	// Encrypt message content
	encryptedContent, err := s.EncryptContent(content, encType, encKey)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt message: %w", err)
	}

	// Create message
	message := &db.Message{
		ID:             uuid.New().String(),
		RoomID:         roomID,
		SenderID:       senderID,
		Content:        encryptedContent,
		EncryptionType: encType,
		EncryptionKey:  encKey,
		Timestamp:      time.Now(),
	}

	// Save to database
	if err := s.db.SaveMessage(message); err != nil {
		return nil, fmt.Errorf("failed to save message: %w", err)
	}

	// Broadcast message event
	s.broadcastEvent(&MessageEvent{
		ID:             message.ID,
		RoomID:         roomID,
		SenderID:       senderID,
		Content:        encryptedContent,
		EncryptionType: encType,
		EncryptionKey:  encKey,
		EventType:      "message",
		Timestamp:      message.Timestamp,
	})

	return message, nil
}

// GetMessages retrieves messages from a room with optional decryption
func (s *ChatService) GetMessages(ctx context.Context, roomID string, limit int, since time.Time, decrypt bool, encKey string) ([]*db.Message, error) {
	messages, err := s.db.GetMessages(roomID, limit, since)
	if err != nil {
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}

	// Optionally decrypt messages if key is provided
	if decrypt && encKey != "" {
		for _, msg := range messages {
			if msg.EncryptionType != 0 && msg.EncryptionKey == encKey {
				decrypted, err := s.DecryptContent(msg.Content, msg.EncryptionType, encKey)
				if err == nil {
					msg.Content = decrypted
				}
			}
		}
	}

	return messages, nil
}

// SubscribeToRoom subscribes to real-time message events in a room
func (s *ChatService) SubscribeToRoom(roomID string) (<-chan *MessageEvent, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ch := make(chan *MessageEvent, 100)
	s.messageChannels[roomID] = append(s.messageChannels[roomID], ch)

	// Return unsubscribe function
	unsubscribe := func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		channels := s.messageChannels[roomID]
		for i, c := range channels {
			if c == ch {
				s.messageChannels[roomID] = append(channels[:i], channels[i+1:]...)
				close(ch)
				break
			}
		}
	}

	return ch, unsubscribe
}

// EncryptContent encrypts content based on encryption type
func (s *ChatService) EncryptContent(content string, encType int, key string) (string, error) {
	switch encType {
	case 0: // No encryption
		return content, nil
	case 1: // Caesar
		shift := 3
		if key != "" {
			// Parse shift from key if provided
			var parsedShift int
			if _, err := fmt.Sscanf(key, "%d", &parsedShift); err == nil {
				shift = parsedShift
			}
		}
		cipher := crypto.NewCaesarCipher(shift)
		return cipher.Encrypt(content), nil
	case 2: // Vigenere
		if key == "" {
			return "", fmt.Errorf("Vigenere cipher requires a key")
		}
		cipher := crypto.NewVigenereCipher(key)
		return cipher.Encrypt(content), nil
	case 3: // Transposition
		columns := 4
		if key != "" {
			var parsedColumns int
			if _, err := fmt.Sscanf(key, "%d", &parsedColumns); err == nil {
				columns = parsedColumns
			}
		}
		cipher := crypto.NewTranspositionCipher(columns)
		return cipher.Encrypt(content), nil
	default:
		return "", fmt.Errorf("unknown encryption type: %d", encType)
	}
}

// DecryptContent decrypts content based on encryption type
func (s *ChatService) DecryptContent(content string, encType int, key string) (string, error) {
	switch encType {
	case 0: // No encryption
		return content, nil
	case 1: // Caesar
		shift := 3
		if key != "" {
			var parsedShift int
			if _, err := fmt.Sscanf(key, "%d", &parsedShift); err == nil {
				shift = parsedShift
			}
		}
		cipher := crypto.NewCaesarCipher(shift)
		return cipher.Decrypt(content), nil
	case 2: // Vigenere
		if key == "" {
			return "", fmt.Errorf("Vigenere cipher requires a key")
		}
		cipher := crypto.NewVigenereCipher(key)
		return cipher.Decrypt(content), nil
	case 3: // Transposition
		columns := 4
		if key != "" {
			var parsedColumns int
			if _, err := fmt.Sscanf(key, "%d", &parsedColumns); err == nil {
				columns = parsedColumns
			}
		}
		cipher := crypto.NewTranspositionCipher(columns)
		return cipher.Decrypt(content), nil
	default:
		return "", fmt.Errorf("unknown encryption type: %d", encType)
	}
}

// GetRoomMembers retrieves all members of a room
func (s *ChatService) GetRoomMembers(ctx context.Context, roomID string) ([]*db.RoomMember, error) {
	members, err := s.db.GetRoomMembers(roomID)
	if err != nil {
		return nil, fmt.Errorf("failed to get room members: %w", err)
	}
	return members, nil
}

// broadcastEvent sends an event to all subscribers of a room
func (s *ChatService) broadcastEvent(event *MessageEvent) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	channels := s.messageChannels[event.RoomID]
	for _, ch := range channels {
		select {
		case ch <- event:
		default:
			// Channel is full, skip this subscriber
			fmt.Printf("Warning: subscriber channel full for room %s\n", event.RoomID)
		}
	}
}

// ValidateEncryptionKey validates if an encryption key is valid for the given type
func (s *ChatService) ValidateEncryptionKey(encType int, key string) error {
	switch encType {
	case 0: // No encryption
		return nil
	case 1: // Caesar
		if key != "" {
			var shift int
			if _, err := fmt.Sscanf(key, "%d", &shift); err != nil {
				return fmt.Errorf("Caesar cipher key must be a number")
			}
			if shift < 1 || shift > 25 {
				return fmt.Errorf("Caesar cipher shift must be between 1 and 25")
			}
		}
		return nil
	case 2: // Vigenere
		if key == "" {
			return fmt.Errorf("Vigenere cipher requires a key")
		}
		// Check if key contains only letters
		for _, ch := range key {
			if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')) {
				return fmt.Errorf("Vigenere cipher key must contain only letters")
			}
		}
		return nil
	case 3: // Transposition
		if key != "" {
			var columns int
			if _, err := fmt.Sscanf(key, "%d", &columns); err != nil {
				return fmt.Errorf("Transposition cipher key must be a number")
			}
			if columns < 2 || columns > 10 {
				return fmt.Errorf("Transposition cipher columns must be between 2 and 10")
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown encryption type: %d", encType)
	}
}

// GetUserStats retrieves statistics for a user
func (s *ChatService) GetUserStats(ctx context.Context, userID string) (map[string]interface{}, error) {
	// This is a placeholder for user statistics
	// In a real implementation, you would query the database for:
	// - Total messages sent
	// - Rooms joined
	// - Active since
	// - Favorite encryption type

	stats := map[string]interface{}{
		"user_id":       userID,
		"messages_sent": 0,
		"rooms_joined":  0,
		"member_since":  time.Now(),
		"last_active":   time.Now(),
	}

	return stats, nil
}

// Cleanup performs cleanup tasks for the service
func (s *ChatService) Cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Close all subscriber channels
	for roomID, channels := range s.messageChannels {
		for _, ch := range channels {
			close(ch)
		}
		delete(s.messageChannels, roomID)
	}
}
