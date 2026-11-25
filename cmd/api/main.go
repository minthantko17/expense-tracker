package main

import (
	"expense-tracker/internal/config"
	"expense-tracker/internal/database"
	"log"
)

func main() {
	cfg := config.Load()
	db, err := database.Connect(cfg.DSN())
	if err != nil {
		log.Println("Connected to database")
	}
	defer db.Close()
	log.Println("Connected to databse")
}
