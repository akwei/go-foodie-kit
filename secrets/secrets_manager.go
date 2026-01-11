package secrets

import (
	"context"
	"encoding/json"
	"fmt"
	"go-foodie-kit/logger"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"go.uber.org/zap"
)

// SysAwsConfig 系统 AWS 配置（用于区分 AWS SDK 的配置类型）
// 用于存储 AWS 服务的配置信息，包括区域和访问凭证
type SysAwsConfig struct {
	Region          string // AWS 区域，例如 "us-east-1"
	AccessKeyId     string // AWS 访问密钥 ID
	SecretAccessKey string // AWS 密钥
}

// LoadSecretsFromManager 从 AWS Secrets Manager 加载密钥并设置为环境变量
// 从指定的 Secrets Manager 密钥中读取 JSON 格式的密钥值，并将其中的键值对设置为环境变量
//
// 参数:
//   - ctx: 上下文对象，用于控制请求的生命周期和取消操作
//   - cfg: AWS SDK 配置对象，包含区域、凭证等信息
//   - secretName: Secrets Manager 中的密钥名称，例如 "prod/database/credentials"
//     如果为空字符串，函数直接返回 nil，不执行任何操作
//
// 返回:
//   - error: 如果加载失败，返回错误信息
//     可能的错误包括：
//     * 无法连接到 AWS Secrets Manager
//     * 密钥不存在或无权访问
//     * 密钥值不是有效的 JSON 格式
//
// 密钥格式要求:
//   - Secrets Manager 中的密钥值必须是 JSON 格式的字符串
//   - JSON 格式示例: {"DB_HOST": "localhost", "DB_PASSWORD": "secret123"}
//   - JSON 中的每个键值对会被设置为环境变量
//
// 使用场景:
//   - 在应用启动时加载敏感配置（数据库密码、API 密钥等）
//   - 避免在配置文件中硬编码敏感信息
//   - 支持密钥的集中管理和轮换
//
// 使用示例:
//   cfg, err := config.LoadAWSConfigFromEnv(ctx)
//   if err != nil {
//       return err
//   }
//   err = secrets.LoadSecretsFromManager(ctx, cfg, "prod/database/credentials")
//   if err != nil {
//       log.Fatal(err)
//   }
//   // 之后可以通过 os.Getenv("DB_HOST") 访问加载的环境变量
func LoadSecretsFromManager(ctx context.Context, cfg aws.Config, secretName string) error {
	if secretName == "" {
		return nil
	}

	// 创建 Secrets Manager 客户端
	client := secretsmanager.NewFromConfig(cfg)

	// 获取密钥值（必须是 JSON 格式的字符串）
	secretValue, err := getSecretValue(ctx, client, secretName)
	if err != nil {
		return fmt.Errorf("failed to get secret from Secrets Manager: %w", err)
	}

	// 解析 JSON 格式的密钥值
	var secrets map[string]string
	if err := json.Unmarshal([]byte(secretValue), &secrets); err != nil {
		return fmt.Errorf("failed to parse secret as JSON: %w", err)
	}

	// 将 JSON 中的每个键值对设置为环境变量
	for key, value := range secrets {
		_ = os.Setenv(key, value)
		logger.Debug("Set environment variable from secret",
			zap.String("env_var", key),
			zap.String("secret_name", secretName),
		)
	}

	logger.Info("Loaded secrets from Secrets Manager",
		zap.String("secret_name", secretName),
		zap.Int("count", len(secrets)),
	)

	return nil
}

// getSecretValue 从 Secrets Manager 获取密钥值（必须是字符串格式）
func getSecretValue(ctx context.Context, client *secretsmanager.Client, secretName string) (string, error) {
	input := &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(secretName),
	}

	result, err := client.GetSecretValue(ctx, input)
	if err != nil {
		return "", fmt.Errorf("failed to get secret value: %w", err)
	}

	// 只支持字符串格式
	if result.SecretString == nil {
		return "", fmt.Errorf("secret value must be a string (JSON format)")
	}

	return *result.SecretString, nil
}

// IsEnabled 检查是否启用了 Secrets Manager 功能
// 通过检查环境变量 AWS_SECRETSMANAGER_ENABLED 是否为 "true" 来判断
//
// 返回:
//   - bool: true 表示启用了 Secrets Manager，false 表示未启用
//
// 使用示例:
//   if secrets.IsEnabled() {
//       // 加载密钥
//   }
func IsEnabled() bool {
	return os.Getenv("AWS_SECRETSMANAGER_ENABLED") == "true"
}

// GetSecretName 从环境变量获取要加载的密钥名称
// 读取环境变量 SECRET_NAME 的值，该值应该是 AWS Secrets Manager 中的密钥名称
//
// 返回:
//   - string: 密钥名称，如果环境变量未设置则返回空字符串
//
// 使用示例:
//   secretName := secrets.GetSecretName()
//   if secretName != "" {
//       err := secrets.LoadSecretsFromManager(ctx, cfg, secretName)
//   }
func GetSecretName() string {
	return os.Getenv("SECRET_NAME")
}
