package main

import (
	"log"

	"github.com/akwei/go-foodie-kit/logger"

	"go.uber.org/zap"
)

func main() {
	logger.DefaultInit()

	configDir := "examples/config/"
	env := "dev"
	cfg, err := Load(configDir, env)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// print cfg
	logger.Info("Loaded config",
		zap.Any("config", cfg),
	)

	defer logger.Sync()
}
