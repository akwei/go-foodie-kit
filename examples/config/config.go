package main

import (
	"fmt"

	"github.com/akwei/go-foodie-kit/config"
)

type Config struct {
	Server  ServerConfig `mapstructure:"server"`
	TestKey string       `mapstructure:"test_key"`
}

type ServerConfig struct {
	Port         string `mapstructure:"port"`
	Environment  string `mapstructure:"environment"`   // 环境：dev/test/prod
	ReadTimeout  int    `mapstructure:"read_timeout"`  // HTTP 读取超时（秒），默认 30 秒
	WriteTimeout int    `mapstructure:"write_timeout"` // HTTP 写入超时（秒），默认 30 秒
	IdleTimeout  int    `mapstructure:"idle_timeout"`  // HTTP 空闲连接超时（秒），默认 120 秒
}

func Load(configDir string, env string) (*Config, error) {
	v, err := config.LoadFromAwsSecrets(configDir, env)
	if err != nil {
		return nil, err
	}

	// 解析完整配置到结构体
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	return &cfg, nil
}
