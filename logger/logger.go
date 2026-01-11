package logger

import (
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var (
	log *zap.Logger
)

// isLocalDevelopment 判断是否为本地开发环境
// local 和 dev 环境使用 Console 格式（易读，适合本地调试）
// test 和 prod 环境使用 JSON 格式（结构化，适合部署环境）
func isLocalDevelopment(env string) bool {
	return env == "local" || env == "dev"
}

// DefaultInit 使用默认配置初始化日志器
// 从环境变量读取配置：
//   - FOODIE_KIT_LOG_LEVEL: 日志级别 (debug/info/warn/error)，默认为 "info"
//   - FOODIE_KIT_ENV: 环境变量 (local/dev/test/prod)，默认为 "dev"
//
// 如果环境变量未设置，将使用默认值进行初始化
func DefaultInit() {
	logLevel := os.Getenv("FOODIE_KIT_LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}
	env := os.Getenv("FOODIE_KIT_ENV")
	// 如果未设置环境变量，env 为空字符串，将使用基础配置
	// 对于 logger 初始化，如果 env 为空，使用 "dev" 作为默认值（开发环境使用 Console 格式，方便调试）
	loggerEnv := env
	if loggerEnv == "" {
		loggerEnv = "dev"
	}
	Init(logLevel, loggerEnv)
}

// Init 初始化日志器，根据环境自动选择配置
// 所有日志都输出到控制台（适合 Docker 部署，stdout/stderr 会被日志收集系统捕获）
//
// 参数:
//   - level: 日志级别，支持以下值：
//     * "debug": 调试级别，包含所有日志（包括 Debug、Info、Warn、Error）
//     * "info": 信息级别，包含 Info、Warn、Error 日志
//     * "warn": 警告级别，包含 Warn、Error 日志
//     * "error": 错误级别，只包含 Error 日志
//     如果传入其他值，默认使用 "info" 级别
//   - environment: 环境标识，用于选择日志格式：
//     * "local" 或 "dev": 使用 Console 格式（易读，适合本地开发调试）
//     * "test" 或 "prod": 使用 JSON 格式（结构化，适合部署环境和日志收集系统）
//
// 特性:
//   - Debug 级别日志会自动启用采样（每秒前100条，之后每100条记录1条），防止日志过多
//   - 自动添加调用者信息（文件名和行号）
//   - Error 级别日志自动包含堆栈跟踪
//   - 时间格式使用 ISO8601 标准格式
//
// 使用示例:
//   logger.Init("info", "dev")  // 开发环境，Info 级别
//   logger.Init("debug", "local")  // 本地环境，Debug 级别
//   logger.Init("warn", "prod")  // 生产环境，Warn 级别
func Init(level string, environment string) {
	var zapLevel zapcore.Level
	switch level {
	case "debug":
		zapLevel = zapcore.DebugLevel
	case "info":
		zapLevel = zapcore.InfoLevel
	case "warn":
		zapLevel = zapcore.WarnLevel
	case "error":
		zapLevel = zapcore.ErrorLevel
	default:
		zapLevel = zapcore.InfoLevel
	}

	// 根据环境选择编码器配置
	var encoderConfig zapcore.EncoderConfig
	var encoder zapcore.Encoder
	isLocal := isLocalDevelopment(environment)

	if isLocal {
		// 本地开发环境：使用 Console 格式，更易读
		encoderConfig = zap.NewDevelopmentEncoderConfig()
		encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		encoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder // 带颜色的日志级别
		encoderConfig.EncodeCaller = zapcore.ShortCallerEncoder
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	} else {
		// 部署环境（dev/test/prod）：使用 JSON 格式，结构化日志（便于日志收集系统处理）
		encoderConfig = zap.NewProductionEncoderConfig()
		encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
		encoderConfig.EncodeLevel = zapcore.LowercaseLevelEncoder
		encoderConfig.EncodeCaller = zapcore.ShortCallerEncoder
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	}

	// 始终输出到控制台（Docker 容器中，stdout/stderr 会被收集）
	writeSyncer := zapcore.AddSync(os.Stdout)

	core := zapcore.NewCore(
		encoder,
		writeSyncer,
		zapLevel,
	)

	// 对于Debug级别日志添加采样，减少日志量（千万级连接场景下非常重要）
	// 采样策略：
	//   - 每秒记录前100条Debug日志
	//   - 之后每100条只记录1条
	//   - Info及以上级别的日志不采样
	if zapLevel == zapcore.DebugLevel {
		samplingConfig := zap.Config{
			Level: zap.NewAtomicLevelAt(zapLevel),
			Sampling: &zap.SamplingConfig{
				Initial:    100, // 每秒最初记录100条
				Thereafter: 100, // 之后每100条记录1条
			},
		}
		core = zapcore.NewSamplerWithOptions(
			core,
			time.Second,                        // 采样周期（每秒）
			samplingConfig.Sampling.Initial,    // 初始数量
			samplingConfig.Sampling.Thereafter, // 之后采样率
		)
	}

	// 添加选项
	options := []zap.Option{
		zap.AddCaller(),                       // 添加调用者信息
		zap.AddCallerSkip(1),                  // 跳过封装函数这一层，显示实际调用位置的代码
		zap.AddStacktrace(zapcore.ErrorLevel), // 错误级别时添加堆栈跟踪
	}

	log = zap.New(core, options...)
}

// Sync 刷新所有缓冲的日志条目
// 在程序退出前调用此方法，确保所有日志都被写入
// 注意：此方法会忽略错误，因为 zap.Logger.Sync() 在某些系统上可能返回错误
func Sync() {
	if log != nil {
		_ = log.Sync()
	}
}

// Info 记录信息级别的日志
// 参数:
//   - msg: 日志消息
//   - fields: 可选的字段列表，用于添加上下文信息
//
// 使用示例:
//   logger.Info("User logged in", zap.String("user_id", "123"), zap.String("ip", "192.168.1.1"))
func Info(msg string, fields ...zap.Field) {
	log.Info(msg, fields...)
}

// Debug 记录调试级别的日志
// 参数:
//   - msg: 日志消息
//   - fields: 可选的字段列表，用于添加上下文信息
//
// 注意: 只有在日志级别设置为 debug 时才会输出
// 使用示例:
//   logger.Debug("Processing request", zap.String("request_id", "req-123"))
func Debug(msg string, fields ...zap.Field) {
	log.Debug(msg, fields...)
}

// Warn 记录警告级别的日志
// 参数:
//   - msg: 日志消息
//   - fields: 可选的字段列表，用于添加上下文信息
//
// 使用示例:
//   logger.Warn("Rate limit approaching", zap.Int("current_rate", 90), zap.Int("limit", 100))
func Warn(msg string, fields ...zap.Field) {
	log.Warn(msg, fields...)
}

// Error 记录错误级别的日志
// 参数:
//   - msg: 日志消息
//   - fields: 可选的字段列表，用于添加上下文信息
//
// 注意: 错误级别的日志会自动包含堆栈跟踪信息
// 使用示例:
//   logger.Error("Failed to connect to database", zap.Error(err), zap.String("host", "localhost"))
func Error(msg string, fields ...zap.Field) {
	log.Error(msg, fields...)
}

// Fatal 记录致命级别的日志并退出程序
// 参数:
//   - msg: 日志消息
//   - fields: 可选的字段列表，用于添加上下文信息
//
// 注意: 调用此方法后程序会立即退出（os.Exit(1)）
// 使用示例:
//   logger.Fatal("Critical error, cannot continue", zap.Error(err))
func Fatal(msg string, fields ...zap.Field) {
	log.Fatal(msg, fields...)
}

// DurationMs 将 time.Duration 转换为毫秒格式的 zap.Field
// 用于统一日志中的时间差输出格式，方便日志分析和监控
//
// 参数:
//   - d: 时间间隔，例如 time.Since(startTime)
//
// 返回:
//   - zap.Field: 格式化的日志字段，键为 "duration_ms"，值为带单位的毫秒字符串（如 "123.45ms"）
//
// 格式说明:
//   - 输出格式为 "%.2fms"，保留两位小数
//   - 例如：123.456ms 会输出为 "123.46ms"
//
// 使用示例:
//   start := time.Now()
//   // ... 执行一些操作 ...
//   logger.Info("Operation completed", logger.DurationMs(time.Since(start)))
func DurationMs(d time.Duration) zap.Field {
	ms := float64(d) / float64(time.Millisecond)
	return zap.String("duration_ms", fmt.Sprintf("%.2fms", ms))
}
