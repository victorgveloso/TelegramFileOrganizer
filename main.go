package main

import (
	"log"
	"os"
	"time"

	"bot/database"
	"bot/handlers"
	"bot/ui"

	"github.com/joho/godotenv"
	"gopkg.in/telebot.v3"
)

func main() {
	// 1. Load Config
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, relying on environment variables")
	}

	token := os.Getenv("TELEGRAM_TOKEN")
	dbDSN := os.Getenv("DATABASE_URL")

	if token == "" || dbDSN == "" {
		log.Fatal("TELEGRAM_TOKEN and DATABASE_URL are required")
	}

	// 2. Initialize Database
	db, err := database.New(dbDSN)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()
	log.Println("Database connected.")

	// 3. Initialize Bot
	pref := telebot.Settings{
		Token:  token,
		Poller: &telebot.LongPoller{Timeout: 10 * time.Second},
	}

	b, err := telebot.NewBot(pref)
	if err != nil {
		log.Fatal(err)
	}

	// 4. Initialize Components
	menuBuilder := ui.NewMenuBuilder(b)
	
	// Use NewBotHandler to ensure SearchCache is initialized
	handler := handlers.NewBotHandler(b, db, menuBuilder)

	// 5. Register Routes
	handler.Register()

	log.Println("Bot is running...")
	b.Start()
}
