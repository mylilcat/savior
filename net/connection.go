package net

import (
	"net"
	"time"
)

// Connection exposes the operations shared by TCP, KCP and WebSocket connections.
// Connection 定义 TCP、KCP 和 WebSocket 连接的通用操作。
type Connection interface {
	// GetId returns the application ID, or nil if none has been set.
	// GetId 返回连接绑定的业务 ID，未设置时返回 nil。
	GetId() any
	// SetId associates an application ID, such as a player ID, with this connection.
	// SetId 为连接绑定业务 ID，例如玩家 ID。
	SetId(id any)
	// IsConnected reports the local connection state. Remote disconnects may take time to detect.
	// IsConnected 返回本地连接状态，检测到对端断开可能有延迟。
	IsConnected() bool
	// Close closes the connection and may discard queued messages.
	// Close 关闭连接，尚未发送的队列消息可能被丢弃。
	Close()
	// Read reads bytes into b. Do not read concurrently with the framework's receiver.
	// Read 将数据读入 b。请勿与框架的接收协程同时读取。
	Read(b []byte) (n int, err error)
	// Write writes directly to the transport and may block.
	// Write 直接写入底层连接，可能阻塞调用方。
	Write(b []byte) (n int, err error)
	// Send queues b without copying it or waiting for space. A full queue drops the message. Keep b unchanged after sending.
	// Send 尝试非阻塞入队，不复制 b，队列满时丢弃本条消息。调用后请勿修改其底层数据。
	Send(b []byte)
	// GetLastReadTime returns the receiver's last activity time, updated after OnRead returns.
	// GetLastReadTime 返回接收协程最近的活动时间，在 OnRead 返回后更新。
	GetLastReadTime() time.Time
	// GetLastWriteTime returns the sender's last activity time. Direct writes do not update it.
	// GetLastWriteTime 返回发送协程最近的活动时间。直接调用 Write 不会更新它。
	GetLastWriteTime() time.Time
	// GetRemoteAddr returns the peer's network address.
	// GetRemoteAddr 返回对端的网络地址。
	GetRemoteAddr() net.Addr
}
