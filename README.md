# go-foodiekit

一个功能丰富的 Go 语言公共组件库，提供配置管理、日志记录、对象池、协程池、密钥管理等常用功能。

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
    "go-foodiekit/config"
    "go-foodiekit/logger"
)

func main() {
    // 初始化日志
    logger.Init("info", "dev")
    defer logger.Sync()

    // 创建配置加载器
    loader := config.NewLoader()
    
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

**环境变量：**
- `ENV`: 环境名称（local/dev/test/prod），用于加载对应的环境配置文件
- `CONFIG_DIR`: 配置文件目录（默认：`configs`）

**环境变量占位符：**
- `${VAR_NAME}`: 使用环境变量值，不存在则返回空字符串
- `${VAR_NAME:default}`: 使用环境变量值，不存在则使用默认值

### 2. 日志组件 (logger)

日志组件基于 zap，自动根据环境选择 Console 或 JSON 格式。

```go
package main

import (
    "go-foodiekit/logger"
    "go.uber.org/zap"
    "time"
)

func main() {
    // 初始化日志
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
- `test/prod` 环境：JSON 格式（结构化，适合日志收集系统）

**Debug 级别采样：**
- 每秒记录前 100 条 Debug 日志
- 之后每 100 条只记录 1 条
- 减少高并发场景下的日志量

### 3. 节点信息 (node)

自动生成实例唯一标识和获取服务器地址。

```go
package main

import (
    "fmt"
    "go-foodiekit/node"
)

func main() {
    // 获取本机 IP
    ip, err := node.GetLocalIP()
    if err != nil {
        panic(err)
    }
    fmt.Println("Local IP:", ip)

    // 创建节点信息
    address := fmt.Sprintf("%s:8080", ip)
    nodeInfo := node.NewServerNodeInfo(address)
    
    fmt.Println("Instance ID:", nodeInfo.InstanceId)
    fmt.Println("Address:", nodeInfo.Address)
}
```

### 4. 字节切片池 (pool)

多级字节切片池，减少内存分配，提升性能。

```go
package main

import (
    "go-foodiekit/pool"
    "fmt"
)

func main() {
    // 获取默认大小的字节切片（4KB）
    buf := pool.GetBytes()
    defer pool.PutBytes(buf)
    
    // 使用 buf 进行操作
    copy(buf, []byte("Hello, World!"))

    // 获取指定大小的字节切片
    largeBuf := pool.GetBytesWithSize(8192) // 8KB
    defer pool.PutBytes(largeBuf)

    // 查看统计信息
    stats := pool.GetBytesPoolStats()
    for _, stat := range stats {
        if stat.Gets > 0 {
            fmt.Printf("Size: %d, Gets: %d, Puts: %d, HitRate: %.2f%%\n",
                stat.Size, stat.Gets, stat.Puts, stat.HitRate)
        }
    }

    // 查看汇总统计
    totalStats := pool.GetBytesPoolTotalStats()
    fmt.Printf("Total Gets: %d, Overall HitRate: %.2f%%\n",
        totalStats.TotalGets, totalStats.OverallHitRate)
}
```

**特性：**
- 多级池化：64B 到 1MB，按 2 的幂次增长
- 自动选择合适大小的池
- 超过 1MB 的 slice 不池化，防止内存泄漏
- 提供详细的统计信息

### 5. 协程池 (pool)

基于 ants 的高性能协程池，支持任务提交、超时控制、优雅关闭等。

```go
package main

import (
    "context"
    "fmt"
    "go-foodiekit/pool"
    "time"
)

func main() {
    // 创建协程池（容量为 10）
    wp, err := pool.NewWorkerPool(10)
    if err != nil {
        panic(err)
    }
    defer wp.Release()

    // 提交任务（异步）
    err = wp.Submit(func() {
        fmt.Println("Task executed")
    })
    if err != nil {
        fmt.Println("Failed to submit task:", err)
    }

    // 提交任务（带上下文）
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

    // 查看统计信息
    stats := wp.GetStats()
    fmt.Printf("Running: %d, Completed: %d, Panics: %d\n",
        stats.Running, stats.TotalCompleted, stats.TotalPanics)

    // 优雅关闭（等待所有任务完成）
    err = wp.ShutdownWithTimeout(10 * time.Second)
    if err != nil {
        fmt.Println("Shutdown timeout:", err)
    }
}
```

**特性：**
- 阻塞模式：池满时等待，不会拒绝任务
- 预分配 goroutine，提升性能
- 自动 panic 恢复和统计
- 支持上下文取消和超时控制
- 提供详细的统计信息

### 6. 密钥管理 (secrets)

AWS Secrets Manager 集成，支持从 AWS 加载密钥并设置为环境变量。

```go
package main

import (
    "context"
    "go-foodiekit/secrets"
    "go-foodiekit/config"
    "go-foodiekit/logger"
)

func main() {
    // 初始化日志
    logger.Init("info", "prod")
    defer logger.Sync()

    // 检查是否启用 Secrets Manager
    if secrets.IsEnabled() {
        secretName := secrets.GetSecretName()
        if secretName != "" {
            // AWS 配置
            awsCfg := &secrets.SysAwsConfig{
                Region:          "us-east-1",
                AccessKeyId:     "your-access-key",
                SecretAccessKey: "your-secret-key",
            }

            // 从 Secrets Manager 加载密钥
            ctx := context.Background()
            err := secrets.LoadSecretsFromManager(ctx, secretName, awsCfg)
            if err != nil {
                logger.Fatal("Failed to load secrets", zap.Error(err))
            }
        }
    }

    // 加载配置（此时环境变量已设置）
    loader := config.NewLoader()
    cfg, err := loader.Load()
    if err != nil {
        logger.Fatal("Failed to load config", zap.Error(err))
    }
}
```

**环境变量：**
- `AWS_SECRETSMANAGER_ENABLED`: 设置为 `true` 启用 Secrets Manager
- `SECRET_NAME`: 要加载的密钥名称

**Secrets Manager 中的密钥格式：**
必须是 JSON 格式的字符串，例如：
```json
{
  "DB_PASSWORD": "secret-password",
  "API_KEY": "secret-api-key"
}
```

### 7. 并发 Map (syncmap)

类型安全的并发 Map，基于泛型实现，提供编译时类型检查。

```go
package main

import (
    "fmt"
    "go-foodiekit/syncmap"
)

func main() {
    // 创建类型安全的 Map
    m := syncmap.NewTypedMap[string, int]()

    // 存储键值对
    m.Store("key1", 100)
    m.Store("key2", 200)

    // 加载值
    value, ok := m.Load("key1")
    if ok {
        fmt.Println("Value:", value)
    }

    // 加载或存储
    value, loaded := m.LoadOrStore("key3", 300)
    fmt.Printf("Value: %d, Loaded: %v\n", value, loaded)

    // 加载并删除
    value, ok = m.LoadAndDelete("key2")
    if ok {
        fmt.Println("Deleted value:", value)
    }

    // 遍历所有键值对
    m.Range(func(key string, value int) bool {
        fmt.Printf("Key: %s, Value: %d\n", key, value)
        return true // 返回 false 停止遍历
    })

    // 检查是否为空
    if m.IsEmpty() {
        fmt.Println("Map is empty")
    }

    // 统计数量
    count := m.Count()
    fmt.Println("Map count:", count)
}
```

**特性：**
- 类型安全：编译时类型检查，避免运行时类型断言错误
- 线程安全：基于 `sync.Map`，支持并发读写
- 泛型实现：支持任意可比较的键类型和任意值类型

## 完整示例

以下是一个完整的使用示例，展示如何组合使用各个组件：

```go
package main

import (
    "context"
    "fmt"
    "go-foodiekit/config"
    "go-foodiekit/logger"
    "go-foodiekit/node"
    "go-foodiekit/pool"
    "go-foodiekit/secrets"
    "go.uber.org/zap"
)

func main() {
    // 1. 初始化日志
    logger.Init("info", "dev")
    defer logger.Sync()

    // 2. 加载密钥（如果启用）
    if secrets.IsEnabled() {
        secretName := secrets.GetSecretName()
        if secretName != "" {
            ctx := context.Background()
            err := secrets.LoadSecretsFromManager(ctx, secretName, nil)
            if err != nil {
                logger.Fatal("Failed to load secrets", zap.Error(err))
            }
        }
    }

    // 3. 加载配置
    loader := config.NewLoader()
    cfg, err := loader.Load()
    if err != nil {
        logger.Fatal("Failed to load config", zap.Error(err))
    }
    loader.LogConfig(cfg)

    // 4. 获取节点信息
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

    // 5. 创建协程池
    wp, err := pool.NewWorkerPool(10)
    if err != nil {
        logger.Fatal("Failed to create worker pool", zap.Error(err))
    }
    defer wp.ShutdownWithTimeout(10)

    // 6. 提交任务
    for i := 0; i < 100; i++ {
        taskID := i
        wp.Submit(func() {
            logger.Info("Task executed", zap.Int("task_id", taskID))
        })
    }

    // 7. 等待所有任务完成
    wp.Wait()

    // 8. 查看统计信息
    stats := wp.GetStats()
    logger.Info("Worker pool stats",
        zap.Int64("total_submitted", stats.TotalSubmitted),
        zap.Int64("total_completed", stats.TotalCompleted),
        zap.Int64("total_panics", stats.TotalPanics),
    )
}
```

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
