package main

import (
	"log"
	"net"
	"net/http"
	"os"

	"chat-app/internal/api"
	"chat-app/internal/db"
	grpcServer "chat-app/internal/grpc"
	pb "chat-app/proto"

	"google.golang.org/grpc"
)

func main() {
	// Get database configuration from environment variables
	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "chatuser")
	dbPassword := getEnv("DB_PASSWORD", "chatpass")
	dbName := getEnv("DB_NAME", "chatdb")

	// Connect to database
	database, err := db.NewPostgresDB(dbHost, dbPort, dbUser, dbPassword, dbName)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer database.Close()

	log.Println("Connected to PostgreSQL database")

	// Start gRPC server
	go startGRPCServer(database)

	// Start REST API server
	startHTTPServer(database)
}

func startGRPCServer(database *db.PostgresDB) {
	port := getEnv("GRPC_PORT", "50051")

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("Failed to listen on port %s: %v", port, err)
	}

	s := grpc.NewServer()
	chatServer := grpcServer.NewServer(database)
	pb.RegisterChatServiceServer(s, chatServer)

	log.Printf("gRPC server starting on port %s", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve gRPC: %v", err)
	}
}

func startHTTPServer(database *db.PostgresDB) {
	port := getEnv("HTTP_PORT", "8080")

	handler := api.NewHandler(database)
	router := handler.SetupRoutes()

	log.Printf("HTTP server starting on port %s", port)
	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatalf("Failed to serve HTTP: %v", err)
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
