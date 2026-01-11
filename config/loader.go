package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/akwei/go-foodie-kit/logger"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Loader 配置加载器，提供通用的配置加载功能
// 支持多环境配置、环境变量占位符替换等功能
type Loader struct {
	configDir string       // 配置文件目录路径
	env       string       // 环境标识（如 dev、test、prod）
	viper     *viper.Viper // 底层 viper 配置实例
}

// NewLoader 创建新的配置加载器实例
// 参数:
//   - configDir: 配置文件目录路径，例如 "/etc/app/config" 或 "./config"
//   - env: 环境标识，用于加载环境特定的配置文件（如 "dev"、"test"、"prod"）
//     如果为空字符串，则只加载基础配置文件
//
// 返回:
//   - *Loader: 配置加载器实例
//
// 使用示例:
//
//	loader := NewLoader("./config", "dev")
func NewLoader(configDir string, env string) *Loader {
	// 获取环境变量（如果未设置，则不加载环境特定配置）

	v := viper.New()
	v.SetConfigType("yaml")
	v.AutomaticEnv()

	return &Loader{
		configDir: configDir,
		env:       env,
		viper:     v,
	}
}

// Load 加载配置文件
// 加载顺序：
// 1. 读取基础配置文件 (config.yaml)
// 2. 读取环境特定配置文件 (config-{env}.yaml)
// 3. 展开环境变量占位符
// 4. 返回配置好的 viper 实例
// 注意：Secrets Manager 的加载应该在调用此方法之前完成
func (l *Loader) Load() (*viper.Viper, error) {
	// 1. 先读取基础配置文件
	baseConfigPath := fmt.Sprintf("%s/config.yaml", l.configDir)
	if err := l.readConfigFile(baseConfigPath); err != nil {
		// 基础配置文件不存在时，继续（环境配置文件可能包含所有配置）
		if !l.isConfigFileNotFound(err) {
			return nil, fmt.Errorf("failed to read base config file: %w", err)
		}
	}

	// 2. 读取环境特定的配置文件（会覆盖基础配置）
	// 只有当环境变量 ENV 被设置时才加载环境特定配置
	if l.env != "" {
		envConfigPath := fmt.Sprintf("%s/config-%s.yaml", l.configDir, l.env)
		if err := l.readConfigFile(envConfigPath); err != nil {
			// 环境配置文件不存在时，只使用基础配置，继续执行
			// 只有当错误不是"文件不存在"时，才返回错误
			if l.isConfigFileNotFound(err) {
				// 文件不存在，继续使用基础配置，不返回错误
				// 继续执行后续步骤
			} else {
				// 如果是其他错误（如文件格式错误），返回错误
				return nil, fmt.Errorf("failed to read env config file: %w", err)
			}
		}
	}

	// 3. 替换配置中的环境变量占位符 ${VAR_NAME} 或 ${VAR_NAME:default}
	if err := l.expandEnvVars(); err != nil {
		return nil, fmt.Errorf("failed to expand environment variables: %w", err)
	}

	// 输出当前使用的环境信息
	envDisplay := l.env
	if envDisplay == "" {
		envDisplay = "not set (using base config only)"
	}
	logger.Info("Configuration loaded",
		zap.String("environment", envDisplay),
		zap.String("config_dir", l.configDir),
	)

	return l.viper, nil
}

// GetViper 获取底层的 viper 实例（用于高级用法）
// 返回:
//   - *viper.Viper: viper 配置实例，可用于直接访问配置值
//
// 注意: 此方法返回的 viper 实例已经加载了所有配置文件，可以直接使用
// 使用示例:
//
//	v := loader.GetViper()
//	dbHost := v.GetString("database.host")
func (l *Loader) GetViper() *viper.Viper {
	return l.viper
}

// readConfigFile 读取配置文件并合并到viper中
func (l *Loader) readConfigFile(configPath string) error {
	// 检查文件是否存在
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// 返回一个可以被识别为配置文件不存在的错误
		// 使用 errors.Join 或直接返回包装后的错误，确保 errors.Is 能识别
		return fmt.Errorf("config file not found: %s: %w", configPath, os.ErrNotExist)
	}

	// 创建临时viper实例读取文件
	tempViper := viper.New()
	tempViper.SetConfigType("yaml")
	tempViper.SetConfigFile(configPath)

	if err := tempViper.ReadInConfig(); err != nil {
		// viper 的 ReadInConfig 也可能返回文件不存在的错误
		// 检查是否是文件不存在错误
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("config file not found: %s: %w", configPath, os.ErrNotExist)
		}
		// 检查是否是 viper 的 ConfigFileNotFoundError
		var configFileNotFoundError viper.ConfigFileNotFoundError
		if errors.As(err, &configFileNotFoundError) {
			return fmt.Errorf("config file not found: %s: %w", configPath, os.ErrNotExist)
		}
		// 其他错误（如格式错误）直接返回
		return err
	}

	// 将临时viper的配置合并到主viper中
	for _, key := range tempViper.AllKeys() {
		l.viper.Set(key, tempViper.Get(key))
	}

	return nil
}

// isConfigFileNotFound 检查错误是否为配置文件不存在
func (l *Loader) isConfigFileNotFound(err error) bool {
	if err == nil {
		return false
	}
	// 检查是否是 viper 的 ConfigFileNotFoundError
	var configFileNotFoundError viper.ConfigFileNotFoundError
	if errors.As(err, &configFileNotFoundError) {
		return true
	}
	// 检查错误链中是否包含 os.IsNotExist 错误
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	// 检查错误信息中是否包含 "config file not found"
	errStr := err.Error()
	return errStr != "" && strings.Contains(errStr, "config file not found")
}

// expandEnvVars 展开配置中的所有环境变量占位符
// 支持格式: ${VAR_NAME} 或 ${VAR_NAME:default_value}
// 类似 Spring Boot 的配置占位符功能
func (l *Loader) expandEnvVars() error {
	// 正则表达式匹配 ${VAR_NAME} 或 ${VAR_NAME:default}
	// 匹配规则: ${变量名} 或 ${变量名:默认值}
	re := regexp.MustCompile(`\$\{([^}:]+)(?::([^}]*))?}`)

	// 获取所有配置键
	allKeys := l.viper.AllKeys()

	// 遍历所有配置项，替换环境变量占位符
	for _, key := range allKeys {
		value := l.viper.Get(key)
		expandedValue, err := l.expandValue(value, re)
		if err != nil {
			return fmt.Errorf("failed to expand value for key %s: %w", key, err)
		}
		if expandedValue != value {
			l.viper.Set(key, expandedValue)
		}
	}

	return nil
}

// expandValue 递归展开值中的环境变量占位符
func (l *Loader) expandValue(value interface{}, re *regexp.Regexp) (interface{}, error) {
	switch v := value.(type) {
	case string:
		return l.expandString(v, re), nil
	case []interface{}:
		result := make([]interface{}, len(v))
		for i, item := range v {
			expanded, err := l.expandValue(item, re)
			if err != nil {
				return nil, err
			}
			result[i] = expanded
		}
		return result, nil
	case map[string]interface{}:
		result := make(map[string]interface{})
		for k, val := range v {
			expanded, err := l.expandValue(val, re)
			if err != nil {
				return nil, err
			}
			result[k] = expanded
		}
		return result, nil
	default:
		return value, nil
	}
}

// expandString 展开字符串中的环境变量占位符
// 支持格式:
//   - ${VAR_NAME} - 使用环境变量值，如果不存在则返回空字符串
//   - ${VAR_NAME:default} - 使用环境变量值，如果不存在则使用默认值
func (l *Loader) expandString(s string, re *regexp.Regexp) string {
	return re.ReplaceAllStringFunc(s, func(match string) string {
		// 提取变量名和默认值
		matches := re.FindStringSubmatch(match)
		if len(matches) < 2 {
			return match
		}

		varName := matches[1]
		defaultValue := ""
		if len(matches) >= 3 {
			defaultValue = matches[2]
		}

		// 获取环境变量值
		envValue := os.Getenv(varName)
		if envValue != "" {
			return envValue
		}

		// 如果环境变量不存在，使用默认值
		if len(matches) >= 3 {
			// 有默认值（即使是空字符串）
			return defaultValue
		}

		// 如果既没有环境变量也没有默认值，返回空字符串（类似Spring Boot）
		return ""
	})
}

// LogConfig 统一输出配置信息（敏感信息会被自动掩码）
// 这个方法动态获取所有配置键并输出，不依赖具体的配置结构，可以复用
//
// 参数:
//   - v: viper 实例，包含已加载的配置
//
// 功能:
//   - 自动识别敏感字段（password、secret、key、token 等）并进行掩码处理
//   - 支持嵌套配置结构的扁平化输出
//   - 自动处理数组类型的配置值
//
// 敏感字段掩码规则:
//   - 密码字段: 显示前2个字符和后2个字符，中间用 *** 替代
//   - URL 中的密码: 掩码 URL 中的密码部分，例如 amqp://user:***@host:port
//   - 密钥字段: 只显示前4个字符，其余用 *** 替代
//
// 使用示例:
//
//	loader.LogConfig(v)
func (l *Loader) LogConfig(v *viper.Viper) {
	if v == nil {
		return
	}

	// 获取所有配置键
	allKeys := v.AllKeys()
	if len(allKeys) == 0 {
		logger.Info("Application configuration: no configuration found")
		return
	}

	// 构建日志字段（递归处理嵌套结构）
	fields := make([]zap.Field, 0)
	for _, key := range allKeys {
		value := v.Get(key)
		l.appendLogFields(key, value, &fields)
	}

	logger.Info("Application configuration", fields...)
}

// appendLogFields 递归处理配置值，将嵌套结构展开为扁平化的字段
// 参数：
//   - key: 配置键（可能包含点号分隔的嵌套键）
//   - value: 配置值
//   - fields: 用于收集日志字段的切片
func (l *Loader) appendLogFields(key string, value interface{}, fields *[]zap.Field) {
	switch v := value.(type) {
	case map[string]interface{}:
		// 嵌套的 map，递归处理每个键
		for k, val := range v {
			nestedKey := key + "." + k
			l.appendLogFields(nestedKey, val, fields)
		}
	case []interface{}:
		// 数组类型，转换为字符串数组
		strs := make([]string, 0, len(v))
		for _, item := range v {
			strs = append(strs, fmt.Sprintf("%v", item))
		}
		*fields = append(*fields, zap.Strings(key, strs))
	default:
		// 基本类型，构建单个字段
		field := l.buildLogField(key, value)
		*fields = append(*fields, field)
	}
}

// buildLogField 根据配置键和值构建日志字段
// 自动识别敏感信息并进行掩码处理
func (l *Loader) buildLogField(key string, value interface{}) zap.Field {
	// 检查是否是敏感字段（密码、密钥等）
	if l.isSensitiveKey(key) {
		if str, ok := value.(string); ok {
			// 如果是 URL，掩码 URL 中的密码
			if strings.Contains(key, "url") {
				return zap.String(key, maskURLPassword(str))
			}
			// 如果是密码字段，掩码密码
			if strings.Contains(key, "password") {
				return zap.String(key, maskPassword(str))
			}
			// 其他敏感字段（密钥等），掩码密钥
			return zap.String(key, maskSecret(str))
		}
	}

	// 根据值的类型构建对应的 zap.Field
	switch v := value.(type) {
	case string:
		return zap.String(key, v)
	case int:
		return zap.Int(key, v)
	case int8:
		return zap.Int8(key, v)
	case int16:
		return zap.Int16(key, v)
	case int32:
		return zap.Int32(key, v)
	case int64:
		return zap.Int64(key, v)
	case uint:
		return zap.Uint(key, v)
	case uint8:
		return zap.Uint8(key, v)
	case uint16:
		return zap.Uint16(key, v)
	case uint32:
		return zap.Uint32(key, v)
	case uint64:
		return zap.Uint64(key, v)
	case float32:
		return zap.Float32(key, v)
	case float64:
		return zap.Float64(key, v)
	case bool:
		return zap.Bool(key, v)
	case []interface{}:
		// 数组类型，转换为字符串数组
		strs := make([]string, 0, len(v))
		for _, item := range v {
			strs = append(strs, fmt.Sprintf("%v", item))
		}
		return zap.Strings(key, strs)
	case map[string]interface{}:
		// Map 类型不应该到达这里，因为已经在 appendLogFields 中处理
		// 如果到达这里，说明是特殊情况，转换为字符串
		return zap.String(key, fmt.Sprintf("%v", v))
	default:
		// 其他类型，转换为字符串
		return zap.String(key, fmt.Sprintf("%v", v))
	}
}

// isSensitiveKey 检查配置键是否是敏感信息
// 敏感字段包括：password, secret, key, token, credential 等
func (l *Loader) isSensitiveKey(key string) bool {
	keyLower := strings.ToLower(key)
	sensitiveKeywords := []string{
		"password",
		"secret",
		"key",
		"token",
		"credential",
		"access_key",
		"secret_key",
		"api_key",
		"auth",
	}

	for _, keyword := range sensitiveKeywords {
		if strings.Contains(keyLower, keyword) {
			return true
		}
	}

	return false
}

// maskPassword 掩码密码，只显示前2个字符和后2个字符，中间用 *** 替代
// 如果密码为空或长度小于4，则返回 "***"
func maskPassword(password string) string {
	if password == "" {
		return "***"
	}
	if len(password) <= 4 {
		return "***"
	}
	return password[:2] + "***" + password[len(password)-2:]
}

// maskSecret 掩码密钥，只显示前4个字符，其余用 *** 替代
// 如果密钥为空，则返回 "***"
func maskSecret(secret string) string {
	if secret == "" {
		return "***"
	}
	if len(secret) <= 4 {
		return "***"
	}
	return secret[:4] + "***"
}

// maskURLPassword 掩码 URL 中的密码
// 例如：amqp://guest:guest@localhost:5672/ -> amqp://guest:***@localhost:5672/
func maskURLPassword(url string) string {
	if url == "" {
		return "***"
	}

	// 查找 @ 符号，如果存在则说明 URL 中包含认证信息
	atIndex := strings.Index(url, "@")
	if atIndex == -1 {
		return url // 没有认证信息，直接返回
	}

	// 查找 :// 之后到 @ 之间的部分
	protocolIndex := strings.Index(url, "://")
	if protocolIndex == -1 {
		return url // 没有协议，直接返回
	}

	// 提取协议部分
	protocol := url[:protocolIndex+3]

	// 提取 @ 之后的部分
	afterAt := url[atIndex:]

	// 提取认证部分（:// 之后到 @ 之前）
	authPart := url[protocolIndex+3 : atIndex]

	// 查找认证部分中的冒号（分隔用户名和密码）
	colonIndex := strings.Index(authPart, ":")
	if colonIndex == -1 {
		return url // 没有密码，直接返回
	}

	// 提取用户名
	username := authPart[:colonIndex]

	// 掩码密码部分
	return protocol + username + ":***" + afterAt
}
