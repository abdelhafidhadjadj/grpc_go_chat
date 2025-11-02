package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"chat-app/internal/crypto"
	"chat-app/internal/db"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// Handler handles REST API requests
type Handler struct {
	db *db.PostgresDB
}

// NewHandler creates a new API handler
func NewHandler(database *db.PostgresDB) *Handler {
	return &Handler{db: database}
}

// SetupRoutes sets up the HTTP routes
func (h *Handler) SetupRoutes() *mux.Router {
	r := mux.NewRouter()

	// User endpoints
	r.HandleFunc("/api/users", h.CreateUser).Methods("POST")

	// Room endpoints
	r.HandleFunc("/api/rooms", h.CreateRoom).Methods("POST")
	r.HandleFunc("/api/rooms/{roomId}/join", h.JoinRoom).Methods("POST")
	r.HandleFunc("/api/rooms/{roomId}/members", h.GetRoomMembers).Methods("GET")
	r.HandleFunc("/api/rooms", h.GetRooms).Methods("GET")
	// Message endpoints
	r.HandleFunc("/api/messages", h.SendMessage).Methods("POST")
	r.HandleFunc("/api/rooms/{roomId}/messages", h.GetMessages).Methods("GET")

	// Encryption endpoints
	r.HandleFunc("/api/encrypt", h.EncryptText).Methods("POST")
	r.HandleFunc("/api/decrypt", h.DecryptText).Methods("POST")

	// Health check
	r.HandleFunc("/health", h.HealthCheck).Methods("GET")

	// Enable CORS
	r.Use(corsMiddleware)

	return r
}

// CreateUserRequest represents user creation request
type CreateUserRequest struct {
	Username string `json:"username"`
}

// CreateUser creates a new user
func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	user := &db.User{
		ID:        uuid.New().String(),
		Username:  req.Username,
		CreatedAt: time.Now(),
	}

	if err := h.db.CreateUser(user); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to create user")
		return
	}

	respondWithJSON(w, http.StatusCreated, user)
}

// CreateRoomRequest represents room creation request
type CreateRoomRequest struct {
	Name string `json:"name"`
}

// CreateRoom creates a new room
func (h *Handler) CreateRoom(w http.ResponseWriter, r *http.Request) {
	var req CreateRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	room := &db.Room{
		ID:        uuid.New().String(),
		Name:      req.Name,
		CreatedAt: time.Now(),
	}

	if err := h.db.CreateRoom(room); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to create room")
		return
	}

	respondWithJSON(w, http.StatusCreated, room)
}

// JoinRoomRequest represents room join request
type JoinRoomRequest struct {
	UserID string `json:"user_id"`
}

// JoinRoom adds a user to a room
func (h *Handler) JoinRoom(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]

	var req JoinRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.db.JoinRoom(roomID, req.UserID); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to join room")
		return
	}

	respondWithJSON(w, http.StatusOK, map[string]string{"status": "joined"})
}

// GetRoomMembers retrieves members of a room
func (h *Handler) GetRoomMembers(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]

	members, err := h.db.GetRoomMembers(roomID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get room members")
		return
	}

	respondWithJSON(w, http.StatusOK, members)
}

// GetRooms retrieves all rooms from the database
func (h *Handler) GetRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := h.db.GetAllRooms()
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get rooms")
		return
	}

	// Si aucune room n'existe, créer les rooms par défaut
	if len(rooms) == 0 {
		defaultRooms := []struct {
			ID   string
			Name string
		}{
			{"default-room", "Général"},
			{"tech-room", "Tech"},
			{"random-room", "Random"},
		}

		for _, defaultRoom := range defaultRooms {
			room := &db.Room{
				ID:        defaultRoom.ID,
				Name:      defaultRoom.Name,
				CreatedAt: time.Now(),
			}
			if err := h.db.CreateRoom(room); err != nil {
				log.Printf("Warning: Failed to create default room %s: %v", defaultRoom.Name, err)
			} else {
				rooms = append(rooms, room)
			}
		}
	}

	respondWithJSON(w, http.StatusOK, rooms)
}

// SendMessageRequest represents message sending request
type SendMessageRequest struct {
	RoomID         string `json:"room_id"`
	SenderID       string `json:"sender_id"`
	Content        string `json:"content"`
	EncryptionType int    `json:"encryption_type"`
	EncryptionKey  string `json:"encryption_key"`
}

// SendMessage sends a message
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	var req SendMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Encrypt message
	encryptedContent, err := h.encryptMessage(req.Content, req.EncryptionType, req.EncryptionKey)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	msg := &db.Message{
		ID:             uuid.New().String(),
		RoomID:         req.RoomID,
		SenderID:       req.SenderID,
		Content:        encryptedContent,
		EncryptionType: req.EncryptionType,
		EncryptionKey:  req.EncryptionKey,
		Timestamp:      time.Now(),
	}

	if err := h.db.SaveMessage(msg); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to save message")
		return
	}

	respondWithJSON(w, http.StatusCreated, msg)
}

// GetMessages retrieves messages from a room
func (h *Handler) GetMessages(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	roomID := vars["roomId"]

	messages, err := h.db.GetMessages(roomID, 50, time.Time{})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get messages")
		return
	}

	respondWithJSON(w, http.StatusOK, messages)
}

// EncryptRequest represents encryption request
type EncryptRequest struct {
	Text           string `json:"text"`
	EncryptionType int    `json:"encryption_type"`
	Key            string `json:"key"`
}

// EncryptText encrypts text
func (h *Handler) EncryptText(w http.ResponseWriter, r *http.Request) {
	var req EncryptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	encrypted, err := h.encryptMessage(req.Text, req.EncryptionType, req.Key)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, map[string]string{"encrypted": encrypted})
}

// DecryptRequest represents decryption request
type DecryptRequest struct {
	Text           string `json:"text"`
	EncryptionType int    `json:"encryption_type"`
	Key            string `json:"key"`
}

// DecryptText decrypts text
func (h *Handler) DecryptText(w http.ResponseWriter, r *http.Request) {
	var req DecryptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	decrypted, err := h.decryptMessage(req.Text, req.EncryptionType, req.Key)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, map[string]string{"decrypted": decrypted})
}

// HealthCheck returns health status
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	respondWithJSON(w, http.StatusOK, map[string]string{"status": "healthy"})
}

// Helper functions

func (h *Handler) encryptMessage(content string, encType int, key string) (string, error) {
	switch encType {
	case 1: // Caesar
		shift := 3
		if key != "" {
			// Parse shift from key
		}
		cipher := crypto.NewCaesarCipher(shift)
		return cipher.Encrypt(content), nil
	case 2: // Vigenere
		cipher := crypto.NewVigenereCipher(key)
		return cipher.Encrypt(content), nil
	case 3: // Transposition
		columns := 4
		if key != "" {
			// Parse columns from key
		}
		cipher := crypto.NewTranspositionCipher(columns)
		return cipher.Encrypt(content), nil
	default:
		return content, nil
	}
}

func (h *Handler) decryptMessage(content string, encType int, key string) (string, error) {
	switch encType {
	case 1: // Caesar
		shift := 3
		cipher := crypto.NewCaesarCipher(shift)
		return cipher.Decrypt(content), nil
	case 2: // Vigenere
		cipher := crypto.NewVigenereCipher(key)
		return cipher.Decrypt(content), nil
	case 3: // Transposition
		columns := 4
		cipher := crypto.NewTranspositionCipher(columns)
		return cipher.Decrypt(content), nil
	default:
		return content, nil
	}
}

func respondWithError(w http.ResponseWriter, code int, message string) {
	respondWithJSON(w, code, map[string]string{"error": message})
}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	response, _ := json.Marshal(payload)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(response)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
