package syncmap

import "sync"

// TypedMap 是一个类型安全的并发 Map，包装 sync.Map
// 使用泛型提供编译时类型检查，避免运行时类型断言
// 线程安全，可以在多个 goroutine 中并发使用
//
// 类型参数:
//   - K: 键的类型，必须是可比较类型（comparable）
//   - V: 值的类型，可以是任意类型（any）
//
// 使用示例:
//   m := syncmap.NewTypedMap[string, int]()
//   m.Store("key", 123)
//   value, ok := m.Load("key")
type TypedMap[K comparable, V any] struct {
	m sync.Map // 底层 sync.Map 实例
}

// NewTypedMap 创建新的 TypedMap 实例
// 返回一个空的、类型安全的并发 Map
//
// 类型参数:
//   - K: 键的类型，必须是可比较类型（comparable）
//   - V: 值的类型，可以是任意类型（any）
//
// 返回:
//   - *TypedMap[K, V]: 新的 TypedMap 实例
//
// 使用示例:
//   m := syncmap.NewTypedMap[string, int]()
//   userMap := syncmap.NewTypedMap[int, *User]()
func NewTypedMap[K comparable, V any]() *TypedMap[K, V] {
	return &TypedMap[K, V]{}
}

// Store 存储键值对到 Map 中
// 如果键已存在，则更新其对应的值
// 线程安全，可以在多个 goroutine 中并发调用
//
// 参数:
//   - key: 要存储的键
//   - value: 要存储的值
//
// 使用示例:
//   m.Store("user_id", 123)
//   m.Store("name", "Alice")
func (m *TypedMap[K, V]) Store(key K, value V) {
	m.m.Store(key, value)
}

// Load 从 Map 中加载键对应的值
// 如果键不存在，返回零值和 false
//
// 参数:
//   - key: 要查找的键
//
// 返回:
//   - V: 键对应的值，如果键不存在则返回类型的零值
//   - bool: 如果键存在返回 true，否则返回 false
//
// 使用示例:
//   value, ok := m.Load("user_id")
//   if ok {
//       fmt.Printf("Found value: %v\n", value)
//   }
func (m *TypedMap[K, V]) Load(key K) (V, bool) {
	val, ok := m.m.Load(key)
	if !ok {
		var zero V
		return zero, false
	}
	return val.(V), true
}

// LoadAndDelete 加载并删除键对应的值（原子操作）
// 这是一个原子操作，相当于先 Load 再 Delete，但保证线程安全
//
// 参数:
//   - key: 要查找并删除的键
//
// 返回:
//   - V: 键对应的值，如果键不存在则返回类型的零值
//   - bool: 如果键存在并成功删除返回 true，否则返回 false
//
// 使用示例:
//   value, deleted := m.LoadAndDelete("temp_key")
//   if deleted {
//       fmt.Printf("Deleted value: %v\n", value)
//   }
func (m *TypedMap[K, V]) LoadAndDelete(key K) (V, bool) {
	val, ok := m.m.LoadAndDelete(key)
	if !ok {
		var zero V
		return zero, false
	}
	return val.(V), true
}

// Delete 从 Map 中删除指定的键
// 如果键不存在，此操作不会产生任何效果
// 线程安全，可以在多个 goroutine 中并发调用
//
// 参数:
//   - key: 要删除的键
//
// 使用示例:
//   m.Delete("old_key")
func (m *TypedMap[K, V]) Delete(key K) {
	m.m.Delete(key)
}

// LoadOrStore 加载值，如果不存在则存储
//
// 返回：
//   - V: 实际的值（已存在的或新存储的）
//   - bool: 是否是新存储的（true 表示新存储，false 表示已存在）
func (m *TypedMap[K, V]) LoadOrStore(key K, value V) (V, bool) {
	val, loaded := m.m.LoadOrStore(key, value)
	if loaded {
		return val.(V), false
	}
	return val.(V), true
}

// Range 遍历 Map 中的所有键值对
// 对每个键值对调用函数 f，如果 f 返回 false，则停止遍历
// 线程安全，但遍历过程中 Map 可能被其他 goroutine 修改
//
// 参数:
//   - f: 遍历函数，接收键和值作为参数
//     返回 true 继续遍历，返回 false 停止遍历
//
// 注意:
//   - 遍历过程中如果 Map 被修改，不保证能看到所有修改
//   - 如果 f 函数中修改了 Map，可能导致死锁或不确定的行为
//
// 使用示例:
//   m.Range(func(key string, value int) bool {
//       fmt.Printf("Key: %s, Value: %d\n", key, value)
//       return true  // 继续遍历
//   })
func (m *TypedMap[K, V]) Range(f func(key K, value V) bool) {
	m.m.Range(func(key, value interface{}) bool {
		return f(key.(K), value.(V))
	})
}

// IsEmpty 检查 Map 是否为空
//
// 性能优化：只检查一次迭代，不需要遍历整个 Map
//
// 返回：
//   - bool: true 表示 Map 为空，false 表示至少有一个元素
func (m *TypedMap[K, V]) IsEmpty() bool {
	empty := true
	m.m.Range(func(key, value interface{}) bool {
		empty = false
		return false // 找到元素就停止
	})
	return empty
}

// Count 统计 Map 中的键值对数量
//
// 注意：此方法需要遍历整个 Map，性能开销较大
// 如果只是检查是否为空，建议使用 IsEmpty() 方法
// 如果需要精确计数且频繁调用，建议维护外部计数器
func (m *TypedMap[K, V]) Count() int {
	count := 0
	m.m.Range(func(key, value interface{}) bool {
		count++
		return true
	})
	return count
}
