// Package config 提供配置加载功能，包括 AWS SDK 配置的加载
package config

import (
	"context"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

// LoadAWSConfigFromEnv 从环境变量加载 AWS SDK 配置
// 该函数会自动读取以下环境变量：
//   - AWS_REGION: AWS 区域（如 us-east-1）
//   - AWS_ACCESS_KEY_ID: AWS 访问密钥 ID
//   - AWS_SECRET_ACCESS_KEY: AWS 密钥
//
// 参数:
//   - ctx: 上下文对象，用于控制请求的生命周期
//
// 返回:
//   - aws.Config: AWS SDK 配置对象
//   - error: 如果配置加载失败，返回错误信息
//
// 注意:
//   - 如果未提供访问密钥和密钥，将使用默认的凭证链（环境变量、IAM 角色、配置文件等）
func LoadAWSConfigFromEnv(ctx context.Context) (aws.Config, error) {
	return LoadAWSConfig(ctx, os.Getenv("AWS_REGION"), os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"))
}

// LoadAWSConfig 根据提供的参数加载 AWS SDK 配置
// 该函数支持两种配置方式：
//  1. 显式凭证：当提供了 accessKeyId 和 secretAccessKey 时，使用静态凭证
//  2. 默认凭证链：当未提供凭证时，使用 AWS SDK 的默认凭证链
//     （包括环境变量、IAM 角色、共享凭证文件、实例配置文件等）
//
// 参数:
//   - ctx: 上下文对象，用于控制请求的生命周期
//   - region: AWS 区域（如 us-east-1），如果为空则使用默认区域或环境变量中的区域
//   - accessKeyId: AWS 访问密钥 ID，如果为空则使用默认凭证链
//   - secretAccessKey: AWS 密钥，如果为空则使用默认凭证链
//
// 返回:
//   - aws.Config: AWS SDK 配置对象，可用于创建 AWS 服务客户端
//   - error: 如果配置加载失败，返回错误信息
//
// 使用示例:
//
//	// 使用显式凭证
//	cfg, err := LoadAWSConfig(ctx, "us-east-1", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY")
//
//	// 使用默认凭证链（推荐用于生产环境，使用 IAM 角色）
//	cfg, err := LoadAWSConfig(ctx, "us-east-1", "", "")
func LoadAWSConfig(ctx context.Context, region, accessKeyId, secretAccessKey string) (aws.Config, error) {
	if accessKeyId != "" && secretAccessKey != "" {
		// 使用显式提供的 AWS 凭证（静态凭证）
		// 适用于本地开发或需要明确指定凭证的场景
		opts := []func(*awsconfig.LoadOptions) error{
			awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
				accessKeyId,
				secretAccessKey,
				"", // session token 为空，通常用于长期凭证
			)),
		}
		// 如果指定了区域，则使用指定的区域
		if region != "" {
			opts = append(opts, awsconfig.WithRegion(region))
		}
		return awsconfig.LoadDefaultConfig(ctx, opts...)
	}

	// 使用默认配置（凭证链）
	// AWS SDK 会按以下顺序查找凭证：
	// 1. 环境变量（AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY）
	// 2. 共享凭证文件（~/.aws/credentials）
	// 3. 共享配置文件（~/.aws/config）
	// 4. IAM 角色（适用于 EC2、ECS、Lambda 等）
	// 5. 其他凭证提供者
	// 注意：当使用默认配置时，region 参数会被忽略，区域将从环境变量或配置文件中读取
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region))
	return cfg, err
}
