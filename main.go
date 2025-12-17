package main

import (
	"log"
	"os"
	"time"

	"bot/database"
	"bot/handlers"
	"bot/services"
	"bot/ui"

	"github.com/joho/godotenv"
	"gopkg.in/telebot.v3"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, relying on environment variables")
	}

	token := os.Getenv("TELEGRAM_TOKEN")
	dbType := os.Getenv("DB_TYPE")
	dbDSN := os.Getenv("DATABASE_URL")
	redisURL := os.Getenv("REDIS_URL")

	if token == "" {
		log.Fatal("TELEGRAM_TOKEN is required")
	}

	// 1. Initialize Database Strategy
	var store database.Storage
	var err error

	switch dbType {
	case "sqlite":
		if dbDSN == "" { dbDSN = "bot.db" }
		store, err = database.NewSQLite(dbDSN)
		log.Printf("Initializing SQLite at %s", dbDSN)
	default: // Postgres default
		if dbDSN == "" { log.Fatal("DATABASE_URL is required for Postgres") }
		store, err = database.NewPostgres(dbDSN)
		log.Println("Initializing PostgreSQL")
	}

	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer store.Close()

	// 2. Initialize Session Store (Redis or Memory)
	var sessionStore services.SessionStore

	if redisURL != "" {
		log.Println("Initializing Redis Session Store...")
		redisStore, err := database.NewRedisSessionStore(redisURL, 24*time.Hour)
		if err != nil {
			log.Fatalf("Failed to connect to Redis: %v", err)
		}
		sessionStore = redisStore
	} else {
		log.Println("Initializing In-Memory Session Store...")
		memStore := services.NewMemorySessionStore(1*time.Hour, 10*time.Minute)
		defer memStore.Stop()
		sessionStore = memStore
	}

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
	handler := handlers.NewBotHandler(b, store, sessionStore, menuBuilder)

	// 5. Register Routes
	handler.Register()

	log.Println("Bot is running...")
	b.Start()
}
