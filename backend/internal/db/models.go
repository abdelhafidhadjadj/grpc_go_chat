package db

import (
	"time"
)

// User represents a chat user
type User struct {
	ID        string    `db:"id" json:"id"`
	Username  string    `db:"username" json:"username"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// Room represents a chat room
type Room struct {
	ID        string    `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// Message represents a chat message
type Message struct {
	ID             string    `db:"id" json:"id"`
	RoomID         string    `db:"room_id" json:"room_id"`
	SenderID       string    `db:"sender_id" json:"sender_id"`
	SenderName     string    `db:"sender_name" json:"sender_name"`
	Content        string    `db:"content" json:"content"`
	EncryptionType int       `db:"encryption_type" json:"encryption_type"`
	EncryptionKey  string    `db:"encryption_key" json:"encryption_key"`
	Timestamp      time.Time `db:"timestamp" json:"timestamp"`
}

// RoomMember represents membership in a room
type RoomMember struct {
	RoomID   string    `db:"room_id" json:"room_id"`
	UserID   string    `db:"user_id" json:"user_id"`
	JoinedAt time.Time `db:"joined_at" json:"joined_at"`
}
