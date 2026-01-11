package config

import (
	"context"
	"fmt"
	"os"

	"github.com/akwei/go-foodie-kit/secrets"

	"github.com/spf13/viper"
)

// LoadFromAwsSecrets 从 AWS Secrets Manager 加载密钥并加载配置文件
// 这是一个两阶段加载过程：
//  1. 第一阶段：加载基础配置文件，获取 AWS 配置信息
//  2. 第二阶段：如果启用了 Secrets Manager，从 AWS 加载密钥并设置为环境变量，然后重新加载配置文件
//
// 参数:
//   - configDir: 配置文件目录路径，例如 "/etc/app/config" 或 "./config"
//   - env: 环境标识，用于加载环境特定的配置文件（如 "dev"、"test"、"prod"）
//
// 返回:
//   - *viper.Viper: 加载完成的 viper 配置实例
//   - error: 如果加载失败，返回错误信息
//
// 环境变量:
//   - AWS_SECRETS_MANAGER_ENABLED: 设置为 "true" 启用 Secrets Manager 功能
//   - AWS_SECRETS_MANAGER_NAME: Secrets Manager 中的密钥名称
//   - AWS_REGION: AWS 区域（如 us-east-1）
//   - AWS_ACCESS_KEY_ID: AWS 访问密钥 ID（可选，如果未提供则使用默认凭证链）
//   - AWS_SECRET_ACCESS_KEY: AWS 密钥（可选，如果未提供则使用默认凭证链）
//
// 工作流程:
//  1. 创建配置加载器并加载基础配置文件
//  2. 从环境变量读取 AWS Secrets Manager 配置
//  3. 如果启用了 Secrets Manager 且指定了密钥名称：
//     a. 使用 AWS 配置创建 Secrets Manager 客户端
//     b. 从 Secrets Manager 获取密钥（必须是 JSON 格式）
//     c. 将 JSON 中的键值对设置为环境变量
//     d. 重新创建配置加载器并重新加载配置文件（此时会展开环境变量占位符）
//  4. 输出配置信息（敏感信息会被掩码）
//
// 使用示例:
//
//	v, err := LoadFromAwsSecrets("./config", "prod")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	dbHost := v.GetString("database.host")
func LoadFromAwsSecrets(configDir string, env string) (*viper.Viper, error) {
	ctx := context.Background()

	// 创建配置加载器
	loader := NewLoader(configDir, env)

	// 第一阶段：加载配置文件（获取 AWS 配置）
	v, err := loader.Load()
	if err != nil {
		return nil, err
	}

	awsSecretsManagerEnabled := os.Getenv("AWS_SECRETS_MANAGER_ENABLED")
	awsSecretsManagerName := os.Getenv("AWS_SECRETS_MANAGER_NAME")

	awsCfg, err := LoadAWSConfigFromEnv(ctx)

	// 如果启用了 Secrets Manager，使用 AWS 配置加载密钥
	if awsSecretsManagerEnabled == "true" {
		if awsSecretsManagerName != "" {
			// 从 Secrets Manager 加载密钥并设置为环境变量
			if err := secrets.LoadSecretsFromManager(ctx, awsCfg, awsSecretsManagerName); err != nil {
				return nil, fmt.Errorf("failed to load secrets from AWS Secrets Manager: %w", err)
			}

			// 第二阶段：重新加载配置文件（包含从 Secrets Manager 加载的环境变量）
			loader = NewLoader(configDir, env)
			v, err = loader.Load()
			if err != nil {
				return nil, err
			}
		}
	}

	loader.LogConfig(v)
	return v, nil
}
