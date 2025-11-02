package grpc

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"chat-app/internal/crypto"
	"chat-app/internal/db"

	pb "chat-app/proto"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedChatServiceServer
	db           *db.PostgresDB
	subscribers  map[string][]chan *pb.Message
	subscriberMu sync.RWMutex

	typingSubscribers  map[string][]chan *pb.TypingResponse
	typingSubscriberMu sync.RWMutex

	readReceiptSubscribers  map[string][]chan *pb.ReadReceipt
	readReceiptSubscriberMu sync.RWMutex
}

func NewServer(database *db.PostgresDB) *Server {
	return &Server{
		db:                     database,
		subscribers:            make(map[string][]chan *pb.Message),
		typingSubscribers:      make(map[string][]chan *pb.TypingResponse),
		readReceiptSubscribers: make(map[string][]chan *pb.ReadReceipt),
	}
}

func (s *Server) SendTyping(ctx context.Context, req *pb.TypingRequest) (*pb.TypingResponse, error) {
	response := &pb.TypingResponse{
		RoomId:    req.RoomId,
		UserId:    req.UserId,
		Username:  req.Username,
		IsTyping:  req.IsTyping,
		Timestamp: time.Now().Unix(),
	}

	// Broadcast to all typing subscribers in the room
	s.notifyTypingSubscribers(req.RoomId, response)

	return response, nil
}

// StreamTyping streams typing indicator events
func (s *Server) StreamTyping(req *pb.StreamTypingRequest, stream pb.ChatService_StreamTypingServer) error {
	typingChan := make(chan *pb.TypingResponse, 100)

	// Add subscriber
	s.typingSubscriberMu.Lock()
	s.typingSubscribers[req.RoomId] = append(s.typingSubscribers[req.RoomId], typingChan)
	s.typingSubscriberMu.Unlock()

	// Remove subscriber on disconnect
	defer func() {
		s.typingSubscriberMu.Lock()
		subs := s.typingSubscribers[req.RoomId]
		for i, ch := range subs {
			if ch == typingChan {
				s.typingSubscribers[req.RoomId] = append(subs[:i], subs[i+1:]...)
				break
			}
		}
		s.typingSubscriberMu.Unlock()
		close(typingChan)
	}()

	// Stream typing events
	for {
		select {
		case typingEvent := <-typingChan:
			if err := stream.Send(typingEvent); err != nil {
				log.Printf("Error sending typing event to stream: %v", err)
				return err
			}
		case <-stream.Context().Done():
			return nil
		}
	}
}

// notifyTypingSubscribers sends a typing event to all subscribers of a room
func (s *Server) notifyTypingSubscribers(roomID string, event *pb.TypingResponse) {
	s.typingSubscriberMu.RLock()
	defer s.typingSubscriberMu.RUnlock()

	for _, ch := range s.typingSubscribers[roomID] {
		select {
		case ch <- event:
		default:
			log.Printf("Warning: typing subscriber channel full for room %s", roomID)
		}
	}
}

// SendMessage handles sending encrypted messages
func (s *Server) SendMessage(ctx context.Context, req *pb.SendMessageRequest) (*pb.SendMessageResponse, error) {
	messageID := uuid.New().String()

	// Encrypt the content based on the encryption type
	encryptedContent, err := s.encryptMessage(req.Content, req.EncryptionType, req.EncryptionKey)
	if err != nil {
		return &pb.SendMessageResponse{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	// Save message to database (ENCRYPTED)
	msg := &db.Message{
		ID:             messageID,
		RoomID:         req.RoomId,
		SenderID:       req.Sender,
		SenderName:     req.SenderName,
		Content:        encryptedContent, // Stocké chiffré
		EncryptionType: int(req.EncryptionType),
		EncryptionKey:  req.EncryptionKey,
		Timestamp:      time.Now(),
	}

	if err := s.db.SaveMessage(msg); err != nil {
		return &pb.SendMessageResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to save message: %v", err),
		}, nil
	}

	// IMPORTANT: Déchiffrer avant d'envoyer aux subscribers
	decryptedContent, err := s.decryptMessage(encryptedContent, req.EncryptionType, req.EncryptionKey)
	if err != nil {
		log.Printf("Warning: Failed to decrypt message for streaming: %v", err)
		decryptedContent = encryptedContent // Fallback au contenu chiffré
	}

	// Notify subscribers with DECRYPTED content
	pbMsg := &pb.Message{
		Id:             messageID,
		Sender:         req.Sender,
		SenderName:     req.SenderName,
		Content:        decryptedContent, // ← Envoyé déchiffré!
		EncryptionType: req.EncryptionType,
		EncryptionKey:  req.EncryptionKey,
		Timestamp:      msg.Timestamp.Unix(),
		RoomId:         req.RoomId,
	}

	s.notifySubscribers(req.RoomId, pbMsg)

	return &pb.SendMessageResponse{
		Success:   true,
		MessageId: messageID,
	}, nil
}

// GetMessages retrieves historical messages (DECRYPTED)
func (s *Server) GetMessages(ctx context.Context, req *pb.GetMessagesRequest) (*pb.GetMessagesResponse, error) {
	sinceTime := time.Unix(req.SinceTimestamp, 0)
	if req.SinceTimestamp == 0 {
		sinceTime = time.Time{}
	}

	messages, err := s.db.GetMessages(req.RoomId, int(req.Limit), sinceTime)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "Failed to get messages: %v", err)
	}

	var pbMessages []*pb.Message
	for _, msg := range messages {
		// Déchiffrer chaque message
		decryptedContent, err := s.decryptMessage(msg.Content, pb.EncryptionType(msg.EncryptionType), msg.EncryptionKey)
		if err != nil {
			log.Printf("Warning: Failed to decrypt message %s: %v", msg.ID, err)
			decryptedContent = msg.Content // Fallback
		}

		pbMessages = append(pbMessages, &pb.Message{
			Id:             msg.ID,
			Sender:         msg.SenderID,
			SenderName:     msg.SenderName,
			Content:        decryptedContent, // ← Envoyé déchiffré!
			EncryptionType: pb.EncryptionType(msg.EncryptionType),
			EncryptionKey:  msg.EncryptionKey,
			Timestamp:      msg.Timestamp.Unix(),
			RoomId:         msg.RoomID,
		})
	}

	return &pb.GetMessagesResponse{Messages: pbMessages}, nil
}

// StreamMessages streams new messages in real-time
func (s *Server) StreamMessages(req *pb.StreamMessagesRequest, stream pb.ChatService_StreamMessagesServer) error {
	msgChan := make(chan *pb.Message, 100)

	s.subscriberMu.Lock()
	s.subscribers[req.RoomId] = append(s.subscribers[req.RoomId], msgChan)
	s.subscriberMu.Unlock()

	defer func() {
		s.subscriberMu.Lock()
		subs := s.subscribers[req.RoomId]
		for i, ch := range subs {
			if ch == msgChan {
				s.subscribers[req.RoomId] = append(subs[:i], subs[i+1:]...)
				break
			}
		}
		s.subscriberMu.Unlock()
		close(msgChan)
	}()

	for {
		select {
		case msg := <-msgChan:
			if err := stream.Send(msg); err != nil {
				log.Printf("Error sending message to stream: %v", err)
				return err
			}
		case <-stream.Context().Done():
			return nil
		}
	}
}

// JoinRoom handles room joining
func (s *Server) JoinRoom(ctx context.Context, req *pb.JoinRoomRequest) (*pb.JoinRoomResponse, error) {
	if err := s.db.JoinRoom(req.RoomId, req.UserId); err != nil {
		return &pb.JoinRoomResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to join room: %v", err),
		}, nil
	}

	return &pb.JoinRoomResponse{Success: true}, nil
}

// encryptMessage encrypts a message based on the encryption type
func (s *Server) encryptMessage(content string, encType pb.EncryptionType, key string) (string, error) {
	switch encType {
	case pb.EncryptionType_CAESAR:
		shift := 3
		if key != "" {
			fmt.Sscanf(key, "%d", &shift)
		}
		cipher := crypto.NewCaesarCipher(shift)
		return cipher.Encrypt(content), nil

	case pb.EncryptionType_VIGENERE:
		if key == "" {
			return "", fmt.Errorf("Vigenere cipher requires a key")
		}
		cipher := crypto.NewVigenereCipher(key)
		return cipher.Encrypt(content), nil

	case pb.EncryptionType_TRANSPOSITION:
		columns := 4
		if key != "" {
			fmt.Sscanf(key, "%d", &columns)
		}
		cipher := crypto.NewTranspositionCipher(columns)
		return cipher.Encrypt(content), nil

	case pb.EncryptionType_NONE:
		return content, nil

	default:
		return "", fmt.Errorf("unknown encryption type")
	}
}

// decryptMessage decrypts a message based on the encryption type
func (s *Server) decryptMessage(content string, encType pb.EncryptionType, key string) (string, error) {
	switch encType {
	case pb.EncryptionType_CAESAR:
		shift := 3
		if key != "" {
			fmt.Sscanf(key, "%d", &shift)
		}
		cipher := crypto.NewCaesarCipher(shift)
		return cipher.Decrypt(content), nil

	case pb.EncryptionType_VIGENERE:
		if key == "" {
			return "", fmt.Errorf("Vigenere cipher requires a key")
		}
		cipher := crypto.NewVigenereCipher(key)
		return cipher.Decrypt(content), nil

	case pb.EncryptionType_TRANSPOSITION:
		columns := 4
		if key != "" {
			fmt.Sscanf(key, "%d", &columns)
		}
		cipher := crypto.NewTranspositionCipher(columns)
		return cipher.Decrypt(content), nil

	case pb.EncryptionType_NONE:
		return content, nil

	default:
		return "", fmt.Errorf("unknown encryption type")
	}
}

// notifySubscribers sends a message to all subscribers of a room
func (s *Server) notifySubscribers(roomID string, msg *pb.Message) {
	s.subscriberMu.RLock()
	defer s.subscriberMu.RUnlock()

	for _, ch := range s.subscribers[roomID] {
		select {
		case ch <- msg:
		default:
			log.Printf("Warning: subscriber channel full for room %s", roomID)
		}
	}
}

// MarkAsRead marks a message as read
func (s *Server) MarkAsRead(ctx context.Context, req *pb.MarkAsReadRequest) (*pb.MarkAsReadResponse, error) {
	if err := s.db.MarkMessageAsRead(req.MessageId, req.UserId); err != nil {
		return &pb.MarkAsReadResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to mark as read: %v", err),
		}, nil
	}

	// Broadcast read receipt
	receipt := &pb.ReadReceipt{
		MessageId: req.MessageId,
		UserId:    req.UserId,
		ReadAt:    time.Now().Unix(),
	}

	// Get room ID from message to notify correct subscribers
	// For simplicity, we broadcast to all rooms - in production, optimize this
	s.notifyReadReceiptSubscribers(receipt)

	return &pb.MarkAsReadResponse{Success: true}, nil
}

// StreamReadReceipts streams read receipt events
func (s *Server) StreamReadReceipts(req *pb.StreamReadReceiptsRequest, stream pb.ChatService_StreamReadReceiptsServer) error {
	receiptChan := make(chan *pb.ReadReceipt, 100)

	// Add subscriber
	s.readReceiptSubscriberMu.Lock()
	s.readReceiptSubscribers[req.RoomId] = append(s.readReceiptSubscribers[req.RoomId], receiptChan)
	s.readReceiptSubscriberMu.Unlock()

	// Remove subscriber on disconnect
	defer func() {
		s.readReceiptSubscriberMu.Lock()
		subs := s.readReceiptSubscribers[req.RoomId]
		for i, ch := range subs {
			if ch == receiptChan {
				s.readReceiptSubscribers[req.RoomId] = append(subs[:i], subs[i+1:]...)
				break
			}
		}
		s.readReceiptSubscriberMu.Unlock()
		close(receiptChan)
	}()

	// Stream read receipts
	for {
		select {
		case receipt := <-receiptChan:
			if err := stream.Send(receipt); err != nil {
				log.Printf("Error sending read receipt to stream: %v", err)
				return err
			}
		case <-stream.Context().Done():
			return nil
		}
	}
}

// notifyReadReceiptSubscribers sends a read receipt to all subscribers
func (s *Server) notifyReadReceiptSubscribers(receipt *pb.ReadReceipt) {
	s.readReceiptSubscriberMu.RLock()
	defer s.readReceiptSubscriberMu.RUnlock()

	// Notify all room subscribers
	for _, channels := range s.readReceiptSubscribers {
		for _, ch := range channels {
			select {
			case ch <- receipt:
			default:
				log.Printf("Warning: read receipt subscriber channel full")
			}
		}
	}
}
