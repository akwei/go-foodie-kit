package pool

import (
	"sync"
	"sync/atomic"
)

const (
	// 默认的字节切片大小：4KB，适合大多数场景
	defaultBytesSize = 4096

	// 最大池化大小：1MB，超过此大小的 slice 不会被池化，防止内存泄漏
	maxPooledSize = 1024 * 1024

	// 最小池化大小：64B，小于此大小的 slice 不会被池化
	minPooledSize = 64

	// 多级池的大小阈值（按 2 的幂次增长）
	// 64B, 128B, 256B, 512B, 1KB, 2KB, 4KB, 8KB, 16KB, 32KB, 64KB, 128KB, 256KB, 512KB, 1MB
	numPools = 15
)

var (
	// 多级池：不同大小的 slice 使用不同的池
	pools [numPools]sync.Pool

	// 统计信息
	gets    [numPools]int64 // 获取次数
	puts    [numPools]int64 // 归还次数
	misses  [numPools]int64 // 未命中次数（需要新分配）
	rejects [numPools]int64 // 拒绝次数（超过最大大小）
)

func init() {
	// 初始化多级池
	for i := 0; i < numPools; i++ {
		size := minPooledSize << i
		pools[i] = sync.Pool{
			New: func(sz int) func() interface{} {
				return func() interface{} {
					b := make([]byte, sz)
					return &b
				}
			}(size),
		}
	}
}

// getPoolIndex 根据大小获取对应的池索引
func getPoolIndex(size int) int {
	if size <= minPooledSize {
		return 0
	}
	if size >= maxPooledSize {
		return -1 // 表示不应该池化
	}
	// 计算需要的最小池索引（向上取整到最近的 2 的幂次）
	idx := 0
	for size > minPooledSize<<idx {
		idx++
	}
	if idx >= numPools {
		return -1
	}
	return idx
}

// GetBytes 从池中获取默认大小的字节切片（4KB）
// 这是一个便捷方法，等同于调用 GetBytesWithSize(4096)
//
// 返回:
//   - []byte: 字节切片，长度和容量都是 4096 字节
//
// 性能:
//   - 如果池中有可用的 slice，直接返回（零分配）
//   - 如果池中没有可用的 slice，会分配新的 slice
//
// 使用示例:
//
//	buf := pool.GetBytes()
//	defer pool.PutBytes(buf)
//	// 使用 buf...
func GetBytes() []byte {
	return GetBytesWithSize(defaultBytesSize)
}

// GetBytesWithSize 从池中获取指定大小的字节切片
// 使用多级池策略，根据请求的大小自动选择最合适的池
//
// 参数:
//   - size: 请求的字节切片大小（字节数）
//   - 如果 size <= 0，返回空的字节切片
//   - 如果 size > maxPooledSize (1MB)，直接分配新 slice，不进行池化
//   - 如果 size < minPooledSize (64B)，使用最小的池（64B）
//
// 返回:
//   - []byte: 字节切片，长度和容量至少为请求的 size
//     实际容量可能大于请求的大小（向上取整到最近的 2 的幂次）
//
// 池化策略:
//   - 多级池：64B, 128B, 256B, 512B, 1KB, 2KB, 4KB, 8KB, 16KB, 32KB, 64KB, 128KB, 256KB, 512KB, 1MB
//   - 如果请求的大小在某个范围内，使用对应大小的池
//   - 如果池中没有可用的 slice，会分配新的 slice
//   - 如果分配的 slice 容量不够，会重新分配并放回原来的 slice
//
// 性能:
//   - 池化可以显著减少内存分配和 GC 压力
//   - 适合频繁分配和释放字节切片的场景
//
// 使用示例:
//
//	buf := pool.GetBytesWithSize(1024)  // 获取 1KB 的 slice
//	defer pool.PutBytes(buf)  // 使用完后归还到池中
func GetBytesWithSize(size int) []byte {
	if size <= 0 {
		return make([]byte, 0)
	}

	idx := getPoolIndex(size)
	if idx < 0 {
		// 超过最大池化大小，直接分配
		atomic.AddInt64(&rejects[0], 1)
		return make([]byte, size)
	}

	atomic.AddInt64(&gets[idx], 1)
	ptr := pools[idx].Get().(*[]byte)
	buf := *ptr

	// 如果容量不够，需要重新分配
	if cap(buf) < size {
		atomic.AddInt64(&misses[idx], 1)
		buf = make([]byte, size)
		// 将原来的指针放回池中（容量可能仍然有用）
		// 重置原来的 slice 长度
		*ptr = (*ptr)[:0]
		pools[idx].Put(ptr)
		return buf
	}

	// 容量足够，重置长度但保留容量
	// 重置为 0，然后扩展到需要的长度
	buf = buf[:0]
	buf = buf[:size]

	return buf
}

// PutBytes 将字节切片放回池中以便重用
// 这是一个重要的性能优化方法，可以减少内存分配和 GC 压力
//
// 参数:
//   - buf: 要归还的字节切片
//
// 池化规则:
//   - 如果 slice 为 nil，直接返回，不进行任何操作
//   - 如果 slice 容量超过 maxPooledSize (1MB)，不会池化（防止内存泄漏）
//   - 如果 slice 容量小于 minPooledSize (64B)，不会池化（避免碎片化）
//   - 其他情况会根据容量大小放入对应的池中
//
// 重要提示:
//   - 调用此方法后，不应再使用传入的 slice，因为底层数组可能被其他 goroutine 重用
//   - 建议使用 defer 确保 slice 被正确归还，例如: defer pool.PutBytes(buf)
//   - 如果 slice 包含敏感数据，归还前应该清零（虽然不强制要求）
//
// 使用示例:
//
//	buf := pool.GetBytes()
//	defer pool.PutBytes(buf)  // 确保归还
//	// 使用 buf...
func PutBytes(buf []byte) {
	if buf == nil {
		return
	}

	cap := cap(buf)
	if cap < minPooledSize || cap > maxPooledSize {
		// 不池化过小或过大的 slice
		return
	}

	idx := getPoolIndex(cap)
	if idx < 0 {
		return
	}

	atomic.AddInt64(&puts[idx], 1)

	// 重置 slice 长度但保留容量
	// 创建一个新的 slice header，指向同一个底层数组但长度为 0
	resetBuf := buf[:0]

	// 分配一个新的 *[]byte 指针，并将重置后的 slice header 复制到其中
	// 这样确保指针指向的 slice header 包含正确的底层数组引用
	ptr := new([]byte)
	*ptr = resetBuf

	// 放回池中
	pools[idx].Put(ptr)
}

// BytesPoolStats 字节池统计信息
type BytesPoolStats struct {
	PoolIndex int     // 池索引
	Size      int     // 该池对应的 slice 大小
	Gets      int64   // 获取次数
	Puts      int64   // 归还次数
	Misses    int64   // 未命中次数
	Rejects   int64   // 拒绝次数
	HitRate   float64 // 命中率（如果 Gets > 0）
}

// GetBytesPoolStats 获取所有字节池的统计信息
// 返回每个池的详细统计，包括获取次数、归还次数、未命中次数等
//
// 返回:
//   - []BytesPoolStats: 所有池的统计信息切片，按池索引排序
//
// 统计信息说明:
//   - PoolIndex: 池索引（0-14）
//   - Size: 该池对应的 slice 大小（字节）
//   - Gets: 从该池获取的次数
//   - Puts: 归还到该池的次数
//   - Misses: 未命中次数（池中没有可用的 slice，需要新分配）
//   - Rejects: 拒绝次数（超过最大池化大小的请求）
//   - HitRate: 命中率（百分比），计算公式: (Gets - Misses) / Gets * 100
//
// 使用示例:
//
//	stats := pool.GetBytesPoolStats()
//	for _, stat := range stats {
//	    fmt.Printf("Pool %d (size=%d): gets=%d, puts=%d, hit_rate=%.2f%%\n",
//	        stat.PoolIndex, stat.Size, stat.Gets, stat.Puts, stat.HitRate)
//	}
func GetBytesPoolStats() []BytesPoolStats {
	stats := make([]BytesPoolStats, numPools)
	for i := 0; i < numPools; i++ {
		size := minPooledSize << i
		gets := atomic.LoadInt64(&gets[i])
		puts := atomic.LoadInt64(&puts[i])
		misses := atomic.LoadInt64(&misses[i])
		rejects := atomic.LoadInt64(&rejects[i])

		hitRate := 0.0
		if gets > 0 {
			hitRate = float64(gets-misses) / float64(gets) * 100.0
		}

		stats[i] = BytesPoolStats{
			PoolIndex: i,
			Size:      size,
			Gets:      gets,
			Puts:      puts,
			Misses:    misses,
			Rejects:   rejects,
			HitRate:   hitRate,
		}
	}
	return stats
}

// ResetStats 重置所有字节池的统计信息
// 将所有计数器（Gets、Puts、Misses、Rejects）重置为 0
//
// 注意: 此方法主要用于测试场景，生产环境不建议频繁调用
// 使用示例:
//
//	pool.ResetStats()  // 重置统计信息
func ResetStats() {
	for i := 0; i < numPools; i++ {
		atomic.StoreInt64(&gets[i], 0)
		atomic.StoreInt64(&puts[i], 0)
		atomic.StoreInt64(&misses[i], 0)
		atomic.StoreInt64(&rejects[i], 0)
	}
}

// BytesPoolTotalStats 字节池汇总统计信息
type BytesPoolTotalStats struct {
	TotalGets      int64   // 总获取次数
	TotalPuts      int64   // 总归还次数
	TotalMisses    int64   // 总未命中次数
	TotalRejects   int64   // 总拒绝次数
	OverallHitRate float64 // 总体命中率
}

// GetBytesPoolTotalStats 获取字节池汇总统计信息
// 汇总所有池的统计信息，提供整体性能指标
//
// 返回:
//   - BytesPoolTotalStats: 汇总统计信息
//
// 统计信息说明:
//   - TotalGets: 所有池的总获取次数
//   - TotalPuts: 所有池的总归还次数
//   - TotalMisses: 所有池的总未命中次数
//   - TotalRejects: 所有池的总拒绝次数
//   - OverallHitRate: 总体命中率（百分比），计算公式: (TotalGets - TotalMisses) / TotalGets * 100
//
// 使用示例:
//
//	totalStats := pool.GetBytesPoolTotalStats()
//	fmt.Printf("Total gets: %d, Total puts: %d, Overall hit rate: %.2f%%\n",
//	    totalStats.TotalGets, totalStats.TotalPuts, totalStats.OverallHitRate)
func GetBytesPoolTotalStats() BytesPoolTotalStats {
	var totalGets, totalPuts, totalMisses, totalRejects int64

	for i := 0; i < numPools; i++ {
		totalGets += atomic.LoadInt64(&gets[i])
		totalPuts += atomic.LoadInt64(&puts[i])
		totalMisses += atomic.LoadInt64(&misses[i])
		totalRejects += atomic.LoadInt64(&rejects[i])
	}

	overallHitRate := 0.0
	if totalGets > 0 {
		overallHitRate = float64(totalGets-totalMisses) / float64(totalGets) * 100.0
	}

	return BytesPoolTotalStats{
		TotalGets:      totalGets,
		TotalPuts:      totalPuts,
		TotalMisses:    totalMisses,
		TotalRejects:   totalRejects,
		OverallHitRate: overallHitRate,
	}
}
