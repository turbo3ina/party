package main

//123

import (
	"log"

	"party/internal/app"
	"party/internal/config"
)

func main() {
	cfg := config.Load()
	server, err := app.NewServer(cfg)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Корпоратив запущен: http://localhost:%s", cfg.Port)
	log.Fatal(server.ListenAndServe())
}
