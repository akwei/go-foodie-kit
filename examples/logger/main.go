package main

import (
	"github.com/akwei/go-foodie-kit/logger"
)

func main() {
	logger.DefaultInit()
	defer logger.Sync()
}
