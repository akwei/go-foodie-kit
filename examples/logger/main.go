package main

import (
	"go-foodiekit/logger"
)

func main() {
	logger.DefaultInit()
	defer logger.Sync()
}
