package main

import (
	"github.com/Chuan81/MeetingNow/backend/api"
	"github.com/Chuan81/MeetingNow/backend/config"
	"github.com/Chuan81/MeetingNow/backend/repository"
	"fmt"
	"log"
)

func main() {
	// Initialize Configuration
	config.InitConfig()

	// Initialize Database
	repository.InitDB()

	// Setup Gin Router
	r := api.SetupRouter()

	// Start Server
	port := fmt.Sprintf(":%d", config.AppConfig.Server.Port)
	log.Printf("MeetingNow server starting on %s...", port)
	if err := r.Run(port); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
