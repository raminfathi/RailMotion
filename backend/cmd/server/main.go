package main

import (
	"log"
	"os"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/raminfathi/railmotion/internal/api"
	"github.com/raminfathi/railmotion/internal/storage"
)

func main() {
	dbPath := os.Getenv("RAILMOTION_DB_PATH")
	if dbPath == "" {
		dbPath = "./data/railmotion.db"
	}
	store, err := storage.NewSQLiteStore(dbPath)
	if err != nil {
		log.Fatalf("failed to initialize SQLite scenario store (%s): %v", dbPath, err)
	}
	defer store.Close()

	app := fiber.New(fiber.Config{
		AppName: "RailMotion TPC/ATP/ATO Engine v2.0",
	})

	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Type, Accept",
		AllowMethods: "GET, POST, DELETE, OPTIONS",
	}))

	api.RegisterRoutesWithStore(app, store)
	api.RegisterWebSocket(app)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("RailMotion v2.0 backend listening on :%s (SQLite: %s)", port, dbPath)
	if err := app.Listen(":" + port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
