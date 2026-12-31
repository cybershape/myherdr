package main

import (
	"log"

	"myherdr/internal/config"
	"myherdr/internal/desktop"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := desktop.Run(cfg); err != nil {
		log.Fatal(err)
	}
}
