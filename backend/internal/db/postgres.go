package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/lib/pq"
)

// PostgresDB handles database operations
type PostgresDB struct {
	db *sql.DB
}

// NewPostgresDB creates a new PostgreSQL database connection
func NewPostgresDB(host, port, user, password, dbname string) (*PostgresDB, error) {
	psqlInfo := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname)

	db, err := sql.Open("postgres", psqlInfo)
	if err != nil {
		return nil, err
	}

	if err = db.Ping(); err != nil {
		return nil, err
	}

	postgresDB := &PostgresDB{db: db}
	if err = postgresDB.createTables(); err != nil {
		return nil, err
	}

	return postgresDB, nil
}

// createTables creates the necessary database tables
func (p *PostgresDB) createTables() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id VARCHAR(50) PRIMARY KEY,
			username VARCHAR(100) UNIQUE NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS rooms (
			id VARCHAR(50) PRIMARY KEY,
			name VARCHAR(100) NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			id VARCHAR(50) PRIMARY KEY,
			room_id VARCHAR(50) NOT NULL,
			sender_id VARCHAR(50) NOT NULL,
			sender_name VARCHAR(100) NOT NULL,
			content TEXT NOT NULL,
			encryption_type INT DEFAULT 0,
			encryption_key VARCHAR(255),
			timestamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (room_id) REFERENCES rooms(id),
			FOREIGN KEY (sender_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS message_reads (
			message_id VARCHAR(50) NOT NULL,
			user_id VARCHAR(50) NOT NULL,
			read_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (message_id, user_id),
			FOREIGN KEY (message_id) REFERENCES messages(id) ON DELETE CASCADE,
			FOREIGN KEY (user_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS room_members (
			room_id VARCHAR(50) NOT NULL,
			user_id VARCHAR(50) NOT NULL,
			joined_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (room_id, user_id),
			FOREIGN KEY (room_id) REFERENCES rooms(id),
			FOREIGN KEY (user_id) REFERENCES users(id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_room_timestamp ON messages(room_id, timestamp DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_message_reads_message ON message_reads(message_id)`,
	}

	for _, query := range queries {
		if _, err := p.db.Exec(query); err != nil {
			return fmt.Errorf("error creating table: %v", err)
		}
	}

	return nil
}

// SaveMessage saves a message to the database
func (p *PostgresDB) SaveMessage(msg *Message) error {
	query := `INSERT INTO messages (id, room_id, sender_id, sender_name, content, encryption_type, encryption_key, timestamp) 
	          VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := p.db.Exec(query, msg.ID, msg.RoomID, msg.SenderID, msg.SenderName, msg.Content,
		msg.EncryptionType, msg.EncryptionKey, msg.Timestamp)
	return err
}

// GetMessages retrieves messages from a room
func (p *PostgresDB) GetMessages(roomID string, limit int, sinceTimestamp time.Time) ([]*Message, error) {
	query := `SELECT id, room_id, sender_id, sender_name, content, encryption_type, encryption_key, timestamp 
	          FROM messages 
	          WHERE room_id = $1 AND timestamp > $2
	          ORDER BY timestamp DESC 
	          LIMIT $3`

	rows, err := p.db.Query(query, roomID, sinceTimestamp, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []*Message
	for rows.Next() {
		msg := &Message{}
		err := rows.Scan(&msg.ID, &msg.RoomID, &msg.SenderID, &msg.SenderName, &msg.Content,
			&msg.EncryptionType, &msg.EncryptionKey, &msg.Timestamp)
		if err != nil {
			return nil, err
		}
		messages = append(messages, msg)
	}

	return messages, nil
}

// CreateUser creates a new user
func (p *PostgresDB) CreateUser(user *User) error {
	query := `INSERT INTO users (id, username, created_at) VALUES ($1, $2, $3)
	          ON CONFLICT (username) DO NOTHING`
	_, err := p.db.Exec(query, user.ID, user.Username, user.CreatedAt)
	return err
}

// CreateRoom creates a new room
func (p *PostgresDB) CreateRoom(room *Room) error {
	query := `INSERT INTO rooms (id, name, created_at) VALUES ($1, $2, $3)`
	_, err := p.db.Exec(query, room.ID, room.Name, room.CreatedAt)
	return err
}

// JoinRoom adds a user to a room
func (p *PostgresDB) JoinRoom(roomID, userID string) error {
	query := `INSERT INTO room_members (room_id, user_id) VALUES ($1, $2)
	          ON CONFLICT DO NOTHING`
	_, err := p.db.Exec(query, roomID, userID)
	return err
}

// GetRoomMembers retrieves members of a room
func (p *PostgresDB) GetRoomMembers(roomID string) ([]*RoomMember, error) {
	query := `SELECT room_id, user_id, joined_at FROM room_members WHERE room_id = $1`

	rows, err := p.db.Query(query, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []*RoomMember
	for rows.Next() {
		member := &RoomMember{}
		err := rows.Scan(&member.RoomID, &member.UserID, &member.JoinedAt)
		if err != nil {
			return nil, err
		}
		members = append(members, member)
	}

	return members, nil
}

// GetAllRooms retrieves all rooms from the database
func (p *PostgresDB) GetAllRooms() ([]*Room, error) {
	query := `SELECT id, name, created_at FROM rooms ORDER BY created_at DESC`

	rows, err := p.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rooms []*Room
	for rows.Next() {
		room := &Room{}
		err := rows.Scan(&room.ID, &room.Name, &room.CreatedAt)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, room)
	}

	return rooms, nil
}

// Close closes the database connection
func (p *PostgresDB) Close() error {
	return p.db.Close()
}

func (p *PostgresDB) MarkMessageAsRead(messageID, userID string) error {
	query := `INSERT INTO message_reads (message_id, user_id, read_at)
	          VALUES ($1, $2, $3)
	          ON CONFLICT (message_id, user_id) DO NOTHING`

	_, err := p.db.Exec(query, messageID, userID, time.Now())
	return err
}

// GetMessageReads retrieves all users who have read a message
func (p *PostgresDB) GetMessageReads(messageID string) ([]string, error) {
	query := `SELECT user_id FROM message_reads WHERE message_id = $1`

	rows, err := p.db.Query(query, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var userIDs []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		userIDs = append(userIDs, userID)
	}

	return userIDs, nil
}

// GetUnreadMessagesCount gets count of unread messages for a user in a room
func (p *PostgresDB) GetUnreadMessagesCount(roomID, userID string) (int, error) {
	query := `SELECT COUNT(*) FROM messages m
	          WHERE m.room_id = $1 
	          AND m.sender_id != $2
	          AND NOT EXISTS (
	              SELECT 1 FROM message_reads mr 
	              WHERE mr.message_id = m.id AND mr.user_id = $2
	          )`

	var count int
	err := p.db.QueryRow(query, roomID, userID).Scan(&count)
	return count, err
}
