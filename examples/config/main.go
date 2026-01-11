package main

import (
	"go-foodie-kit/logger"
	"log"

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
