package node

import (
	"errors"
	"net"

	"github.com/google/uuid"
)

// ServerNodeInfo 服务器节点信息（单例，程序启动时生成）
// 用于标识和追踪服务实例，适用于分布式系统场景
type ServerNodeInfo struct {
	InstanceId string // 实例唯一标识（UUID），每次创建时自动生成，确保全局唯一
	Address    string // 服务器地址，格式为 "IP:Port"，例如 "192.168.1.1:8080"
}

// GetLocalIP 获取本机 IP 地址
//
// 优先返回非回环、非链路本地的 IPv4 地址
// 如果找不到，返回错误
//
// 返回：
//   - string: 本机 IP 地址（IPv4）
//   - error: 如果找不到 IP 地址则返回错误
func GetLocalIP() (string, error) {
	// 遍历所有网络接口
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}

	// 优先查找非回环、非链路本地的 IPv4 地址
	for _, iface := range interfaces {
		// 跳过回环接口和未启用的接口
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			// 检查是否是 IPNet 类型
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}

			// 只处理 IPv4 地址
			ip := ipNet.IP.To4()
			if ip == nil {
				continue
			}

			// 跳过回环地址和链路本地地址
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}

			// 找到第一个符合条件的 IP 地址
			return ip.String(), nil
		}
	}

	// 如果找不到，返回错误
	return "", errors.New("no suitable local IP address found")
}

// NewServerNodeInfo 创建服务器节点信息实例
// 每次调用都会生成新的 UUID，确保每个实例的唯一性
//
// 参数:
//   - address: 服务器地址，格式为 "IP:Port"，例如 "192.168.1.1:8080"
//     如果地址为空字符串，InstanceId 仍然会生成，但 Address 字段为空
//
// 返回:
//   - *ServerNodeInfo: 服务器节点信息实例
//
// 使用场景:
//   - 分布式系统中的服务实例标识
//   - 日志追踪和关联
//   - 服务注册和发现
//
// 使用示例:
//   nodeInfo := NewServerNodeInfo("192.168.1.1:8080")
//   logger.Info("Server started", zap.String("instance_id", nodeInfo.InstanceId), zap.String("address", nodeInfo.Address))
func NewServerNodeInfo(address string) *ServerNodeInfo {
	return &ServerNodeInfo{
		InstanceId: uuid.New().String(),
		Address:    address,
	}
}
