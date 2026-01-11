# go-foodie-kit

一个功能丰富的 Go 语言公共组件库，提供配置管理、日志记录、对象池、协程池、密钥管理等常用功能。

> **注意**: 所有方法都已添加详细的中文注释，方便开发者理解和使用。

## 功能特性

- 📦 **配置管理** - 支持 YAML 配置文件、环境变量占位符、敏感信息自动掩码
- 📝 **日志组件** - 基于 zap，支持 Console/JSON 格式，自动适配开发/生产环境
- 🏷️ **节点信息** - 自动生成实例唯一标识和获取服务器地址
- 💾 **对象池** - 字节切片池（多级池化）和协程池（基于 ants）
- 🔐 **密钥管理** - AWS Secrets Manager 集成，支持密钥自动加载
- 🗺️ **并发 Map** - 类型安全的并发 Map，基于泛型实现

## 安装

```bash
go get go-foodie-kit
```

## 快速开始

### 1. 配置管理 (config)

配置加载器支持多环境配置、环境变量占位符和敏感信息自动掩码。

```go
package main

import (
    "go-foodie-kit/config"
    "go-foodie-kit/logger"
    "go.uber.org/zap"
)

func main() {
    // 初始化日志
    logger.Init("info", "dev")
    defer logger.Sync()

    // 创建配置加载器
    // configDir: 配置文件目录路径
    // env: 环境标识（如 "dev"、"test"、"prod"），如果为空则只加载基础配置
    loader := config.NewLoader("./config", "dev")
    
    // 加载配置
    cfg, err := loader.Load()
    if err != nil {
        logger.Fatal("Failed to load config", zap.Error(err))
    }

    // 使用配置
    dbHost := cfg.GetString("database.host")
    dbPort := cfg.GetInt("database.port")
    
    // 输出配置（敏感信息会自动掩码）
    loader.LogConfig(cfg)
}
```

**配置文件结构：**

```yaml
# configs/config.yaml (基础配置)
database:
  host: ${DB_HOST:localhost}
  port: ${DB_PORT:3306}
  username: ${DB_USER:root}
  password: ${DB_PASSWORD:password}

# configs/config-dev.yaml (开发环境配置，会覆盖基础配置)
database:
  host: localhost
  port: 3306
```

**配置加载顺序：**
1. 先加载基础配置文件 `config.yaml`
2. 如果指定了环境（env 参数不为空），加载环境特定配置文件 `config-{env}.yaml`（会覆盖基础配置）
3. 展开配置中的环境变量占位符 `${VAR_NAME}` 或 `${VAR_NAME:default}`
4. 返回配置好的 viper 实例

**环境变量占位符：**
- 支持在配置文件中使用 `${VAR_NAME}` 或 `${VAR_NAME:default}` 格式
- 如果环境变量不存在，`${VAR_NAME}` 返回空字符串，`${VAR_NAME:default}` 返回默认值

**敏感信息自动掩码：**
- 自动识别敏感字段（password、secret、key、token 等）
- 密码字段：显示前2个字符和后2个字符，中间用 `***` 替代
- URL 中的密码：掩码 URL 中的密码部分，例如 `amqp://user:***@host:port`
- 密钥字段：只显示前4个字符，其余用 `***` 替代

### 2. 日志组件 (logger)

日志组件基于 zap，自动根据环境选择 Console 或 JSON 格式。

```go
package main

import (
    "go-foodie-kit/logger"
    "go.uber.org/zap"
    "time"
)

func main() {
    // 方式1: 使用默认配置（从环境变量读取）
    // 环境变量: FOODIE_KIT_LOG_LEVEL (默认: "info")
    // 环境变量: FOODIE_KIT_ENV (默认: "dev")
    logger.DefaultInit()
    defer logger.Sync()

    // 方式2: 手动指定配置
    // level: debug/info/warn/error
    // environment: local/dev/test/prod
    logger.Init("info", "dev")
    defer logger.Sync()

    // 使用日志
    logger.Info("Application started",
        zap.String("version", "1.0.0"),
        zap.Int("port", 8080),
    )

    logger.Debug("Debug message",
        zap.String("key", "value"),
    )

    logger.Warn("Warning message")
    logger.Error("Error message", zap.Error(err))

    // 记录耗时
    start := time.Now()
    // ... 执行操作
    logger.Info("Operation completed",
        logger.DurationMs(time.Since(start)),
    )
}
```

**日志格式：**
- `local/dev` 环境：Console 格式（易读，适合本地开发）
  - 带颜色的日志级别
  - 显示调用者信息（文件名和行号）
- `test/prod` 环境：JSON 格式（结构化，适合日志收集系统）
  - 标准 JSON 格式，便于日志分析工具处理

**Debug 级别采样：**
- 每秒记录前 100 条 Debug 日志
- 之后每 100 条只记录 1 条
- 减少高并发场景下的日志量（千万级连接场景下非常重要）

**特性：**
- 自动添加调用者信息（文件名和行号）
- Error 级别日志自动包含堆栈跟踪
- 时间格式使用 ISO8601 标准格式
- 所有日志输出到控制台（适合 Docker 部署，stdout/stderr 会被日志收集系统捕获）

### 3. 节点信息 (node)

自动生成实例唯一标识和获取服务器地址。

```go
package main

import (
    "fmt"
    "go-foodie-kit/node"
    "go-foodie-kit/logger"
    "go.uber.org/zap"
)

func main() {
    // 获取本机 IP（优先返回非回环、非链路本地的 IPv4 地址）
    ip, err := node.GetLocalIP()
    if err != nil {
        logger.Fatal("Failed to get local IP", zap.Error(err))
    }
    fmt.Println("Local IP:", ip)

    // 创建节点信息（每次调用都会生成新的 UUID，确保每个实例的唯一性）
    address := fmt.Sprintf("%s:8080", ip)
    nodeInfo := node.NewServerNodeInfo(address)
    
    logger.Info("Server node info",
        zap.String("instance_id", nodeInfo.InstanceId),
        zap.String("address", nodeInfo.Address),
    )
}
```

**使用场景：**
- 分布式系统中的服务实例标识
- 日志追踪和关联
- 服务注册和发现

### 4. 字节切片池 (pool)

多级字节切片池，减少内存分配，提升性能。

```go
package main

import (
    "go-foodie-kit/pool"
    "fmt"
)

func main() {
    // 获取默认大小的字节切片（4KB）
    buf := pool.GetBytes()
    defer pool.PutBytes(buf)  // 确保归还到池中
    
    // 使用 buf 进行操作
    copy(buf, []byte("Hello, World!"))

    // 获取指定大小的字节切片
    // 会自动选择最合适的池（多级池策略）
    largeBuf := pool.GetBytesWithSize(8192) // 8KB
    defer pool.PutBytes(largeBuf)

    // 查看每个池的详细统计信息
    stats := pool.GetBytesPoolStats()
    for _, stat := range stats {
        if stat.Gets > 0 {
            fmt.Printf("Pool %d (size=%d): gets=%d, puts=%d, misses=%d, hit_rate=%.2f%%\n",
                stat.PoolIndex, stat.Size, stat.Gets, stat.Puts, stat.Misses, stat.HitRate)
        }
    }

    // 查看汇总统计信息
    totalStats := pool.GetBytesPoolTotalStats()
    fmt.Printf("Total Gets: %d, Total Puts: %d, Overall HitRate: %.2f%%\n",
        totalStats.TotalGets, totalStats.TotalPuts, totalStats.OverallHitRate)
}
```

**特性：**
- 多级池化：64B, 128B, 256B, 512B, 1KB, 2KB, 4KB, 8KB, 16KB, 32KB, 64KB, 128KB, 256KB, 512KB, 1MB（按 2 的幂次增长）
- 自动选择合适大小的池（向上取整到最近的 2 的幂次）
- 超过 1MB 的 slice 不池化，防止内存泄漏
- 小于 64B 的 slice 不池化，避免碎片化
- 提供详细的统计信息（获取次数、归还次数、未命中次数、命中率等）
- 线程安全，支持并发访问

**重要提示：**
- 调用 `PutBytes` 后不应再使用传入的 slice，因为底层数组可能被其他 goroutine 重用
- 建议使用 `defer pool.PutBytes(buf)` 确保 slice 被正确归还

### 5. 协程池 (pool)

基于 ants 的高性能协程池，支持任务提交、超时控制、优雅关闭等。

```go
package main

import (
    "context"
    "fmt"
    "go-foodie-kit/pool"
    "time"
)

func main() {
    // 创建协程池（容量为 10）
    // 建议根据 CPU 核心数和任务类型设置，通常为 CPU 核心数的 2-4 倍
    wp, err := pool.NewWorkerPool(10)
    if err != nil {
        panic(err)
    }
    defer wp.Shutdown()  // 优雅关闭，等待所有任务完成

    // 提交任务（异步，阻塞模式，池满时等待）
    err = wp.Submit(func() {
        fmt.Println("Task executed")
    })
    if err != nil {
        fmt.Println("Failed to submit task:", err)
    }

    // 提交任务（带上下文，支持取消）
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    err = wp.SubmitWithContext(ctx, func() {
        fmt.Println("Task with context")
    })

    // 提交任务（带超时）
    err = wp.SubmitWithTimeout(func() {
        fmt.Println("Task with timeout")
    }, 3*time.Second)

    // 提交任务并等待完成
    err = wp.SubmitWithWait(func() {
        fmt.Println("Task with wait")
    })
    wp.Wait() // 等待所有通过 SubmitWithWait 提交的任务完成

    // 查看实时状态
    fmt.Printf("Running: %d, Free: %d, Cap: %d, Waiting: %d\n",
        wp.Running(), wp.Free(), wp.Cap(), wp.Waiting())

    // 查看统计信息
    stats := wp.GetStats()
    fmt.Printf("Total Submitted: %d, Completed: %d, Panics: %d, Rejected: %d\n",
        stats.TotalSubmitted, stats.TotalCompleted, stats.TotalPanics, stats.TotalRejected)

    // 优雅关闭（带超时控制）
    err = wp.ShutdownWithTimeout(10 * time.Second)
    if err != nil {
        fmt.Println("Shutdown timeout:", err)
    }
}
```

**特性：**
- 阻塞模式：池满时等待，不会拒绝任务（除非池已释放）
- 预分配 goroutine，提升性能
- 自动 panic 恢复和统计（panic 不会导致程序崩溃）
- 支持上下文取消和超时控制
- 提供详细的统计信息（提交、完成、拒绝、panic 等）
- 线程安全，支持并发提交任务
- 优雅关闭：支持等待所有任务完成后再释放

**方法说明：**
- `Submit()`: 异步提交任务，不等待完成
- `SubmitWithContext()`: 带上下文的任务提交，支持取消
- `SubmitWithTimeout()`: 带超时的任务提交
- `SubmitWithWait()`: 提交任务并等待完成（使用 WaitGroup）
- `Wait()`: 等待所有通过 `SubmitWithWait` 提交的任务完成
- `WaitWithTimeout()`: 带超时的等待
- `Shutdown()`: 优雅关闭，无限等待所有任务完成
- `ShutdownWithTimeout()`: 优雅关闭，带超时控制

### 6. 密钥管理 (secrets)

AWS Secrets Manager 集成，支持从 AWS 加载密钥并设置为环境变量。

```go
package main

import (
    "context"
    "go-foodie-kit/secrets"
    "go-foodie-kit/config"
    "go-foodie-kit/logger"
    "go.uber.org/zap"
)

func main() {
    // 初始化日志
    logger.Init("info", "prod")
    defer logger.Sync()

    // 检查是否启用 Secrets Manager
    if secrets.IsEnabled() {
        secretName := secrets.GetSecretName()
        if secretName != "" {
            // 从环境变量加载 AWS 配置
            ctx := context.Background()
            awsCfg, err := config.LoadAWSConfigFromEnv(ctx)
            if err != nil {
                logger.Fatal("Failed to load AWS config", zap.Error(err))
            }

            // 从 Secrets Manager 加载密钥并设置为环境变量
            err = secrets.LoadSecretsFromManager(ctx, awsCfg, secretName)
            if err != nil {
                logger.Fatal("Failed to load secrets", zap.Error(err))
            }
        }
    }

    // 加载配置（此时环境变量已设置，配置中的占位符会被展开）
    loader := config.NewLoader("./config", "prod")
    cfg, err := loader.Load()
    if err != nil {
        logger.Fatal("Failed to load config", zap.Error(err))
    }
}
```

**或者使用便捷方法：**

```go
// 使用 LoadFromAwsSecrets 一步完成 AWS Secrets Manager 加载和配置加载
cfg, err := config.LoadFromAwsSecrets("./config", "prod")
if err != nil {
    logger.Fatal("Failed to load config", zap.Error(err))
}
```

**环境变量：**
- `AWS_SECRETSMANAGER_ENABLED`: 设置为 `true` 启用 Secrets Manager
- `SECRET_NAME`: 要加载的密钥名称（Secrets Manager 中的密钥名称）
- `AWS_REGION`: AWS 区域（如 us-east-1）
- `AWS_ACCESS_KEY_ID`: AWS 访问密钥 ID（可选，如果未提供则使用默认凭证链）
- `AWS_SECRET_ACCESS_KEY`: AWS 密钥（可选，如果未提供则使用默认凭证链）

**Secrets Manager 中的密钥格式：**
必须是 JSON 格式的字符串，例如：
```json
{
  "DB_PASSWORD": "secret-password",
  "API_KEY": "secret-api-key"
}
```

**工作流程：**
1. 从环境变量读取 AWS 配置
2. 创建 Secrets Manager 客户端
3. 从 Secrets Manager 获取密钥（JSON 格式）
4. 将 JSON 中的键值对设置为环境变量
5. 后续配置加载时会自动展开环境变量占位符

**使用场景：**
- 在应用启动时加载敏感配置（数据库密码、API 密钥等）
- 避免在配置文件中硬编码敏感信息
- 支持密钥的集中管理和轮换

### 7. 并发 Map (syncmap)

类型安全的并发 Map，基于泛型实现，提供编译时类型检查。

```go
package main

import (
    "fmt"
    "go-foodie-kit/syncmap"
)

func main() {
    // 创建类型安全的 Map
    // K: 键的类型，必须是可比较类型（comparable）
    // V: 值的类型，可以是任意类型（any）
    m := syncmap.NewTypedMap[string, int]()

    // 存储键值对
    m.Store("key1", 100)
    m.Store("key2", 200)

    // 加载值
    value, ok := m.Load("key1")
    if ok {
        fmt.Println("Value:", value)
    }

    // 加载或存储（原子操作）
    value, loaded := m.LoadOrStore("key3", 300)
    fmt.Printf("Value: %d, Loaded: %v\n", value, loaded)

    // 加载并删除（原子操作）
    value, ok = m.LoadAndDelete("key2")
    if ok {
        fmt.Println("Deleted value:", value)
    }

    // 删除键
    m.Delete("key1")

    // 遍历所有键值对
    m.Range(func(key string, value int) bool {
        fmt.Printf("Key: %s, Value: %d\n", key, value)
        return true // 返回 false 停止遍历
    })

    // 检查是否为空（性能优化：只检查一次迭代）
    if m.IsEmpty() {
        fmt.Println("Map is empty")
    }

    // 统计数量（需要遍历整个 Map，性能开销较大）
    count := m.Count()
    fmt.Println("Map count:", count)
}
```

**特性：**
- 类型安全：编译时类型检查，避免运行时类型断言错误
- 线程安全：基于 `sync.Map`，支持并发读写
- 泛型实现：支持任意可比较的键类型和任意值类型
- 零值处理：`Load` 和 `LoadAndDelete` 在键不存在时返回类型的零值

**性能提示：**
- `IsEmpty()`: 只检查一次迭代，性能较好，适合检查是否为空
- `Count()`: 需要遍历整个 Map，性能开销较大，如果只是检查是否为空，建议使用 `IsEmpty()`
- 如果需要精确计数且频繁调用，建议维护外部计数器

## 完整示例

以下是一个完整的使用示例，展示如何组合使用各个组件：

```go
package main

import (
    "context"
    "fmt"
    "go-foodie-kit/config"
    "go-foodie-kit/logger"
    "go-foodie-kit/node"
    "go-foodie-kit/pool"
    "go.uber.org/zap"
    "time"
)

func main() {
    // 1. 初始化日志（使用默认配置，从环境变量读取）
    logger.DefaultInit()
    defer logger.Sync()

    // 2. 加载配置（如果启用了 AWS Secrets Manager，会自动加载密钥）
    cfg, err := config.LoadFromAwsSecrets("./config", "dev")
    if err != nil {
        logger.Fatal("Failed to load config", zap.Error(err))
    }

    // 3. 获取节点信息
    ip, err := node.GetLocalIP()
    if err != nil {
        logger.Fatal("Failed to get local IP", zap.Error(err))
    }
    address := fmt.Sprintf("%s:%d", ip, cfg.GetInt("server.port"))
    nodeInfo := node.NewServerNodeInfo(address)
    logger.Info("Server node info",
        zap.String("instance_id", nodeInfo.InstanceId),
        zap.String("address", nodeInfo.Address),
    )

    // 4. 创建协程池
    wp, err := pool.NewWorkerPool(10)
    if err != nil {
        logger.Fatal("Failed to create worker pool", zap.Error(err))
    }
    defer wp.ShutdownWithTimeout(10 * time.Second)

    // 5. 提交任务
    for i := 0; i < 100; i++ {
        taskID := i
        wp.Submit(func() {
            logger.Info("Task executed", zap.Int("task_id", taskID))
        })
    }

    // 6. 等待所有任务完成
    wp.Wait()

    // 7. 查看统计信息
    stats := wp.GetStats()
    logger.Info("Worker pool stats",
        zap.Int64("total_submitted", stats.TotalSubmitted),
        zap.Int64("total_completed", stats.TotalCompleted),
        zap.Int64("total_panics", stats.TotalPanics),
        zap.Int64("total_rejected", stats.TotalRejected),
    )
}
```

## API 文档

所有方法都已添加详细的中文注释，包括：
- 功能说明
- 参数说明
- 返回值说明
- 使用示例
- 注意事项
- 性能提示（如适用）

可以通过 IDE 的代码提示或查看源代码获取完整的 API 文档。

## 依赖

主要依赖：
- `github.com/spf13/viper` - 配置管理
- `go.uber.org/zap` - 日志组件
- `github.com/panjf2000/ants/v2` - 协程池
- `github.com/aws/aws-sdk-go-v2` - AWS SDK
- `github.com/google/uuid` - UUID 生成

## 许可证

MIT License

## 贡献

欢迎提交 Issue 和 Pull Request！

## 更新日志

### 最新更新
- ✅ 为所有方法添加了详细的中文注释
- ✅ 完善了配置加载器的文档和示例
- ✅ 更新了日志组件的使用说明
- ✅ 补充了所有组件的特性说明和使用场景
