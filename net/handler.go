package net

// Handler holds optional connection callbacks.
// Handler 保存可选的连接回调。
type Handler struct {
	// OnConnect runs after the I/O goroutines start and may overlap with OnRead.
	// OnConnect 在收发协程启动后执行，可能与 OnRead 并发运行。
	OnConnect func(c Connection)
	// OnDisconnect runs serially for each server. Return promptly to avoid delaying other disconnects.
	// 同一服务端的 OnDisconnect 串行执行，应尽快返回，避免拖慢其他连接的清理。
	OnDisconnect func(c Connection)
	// OnRead receives a chunk of bytes that may contain only part of a message.
	// OnRead 接收一段字节，可能只包含一条消息的一部分。
	OnRead func(c Connection, data []byte)
	// OnIdle runs when an idle threshold is exceeded. The handler decides whether to close the connection.
	// OnIdle 在空闲时间超过阈值时执行，由回调决定是否关闭连接。
	OnIdle func(c Connection)
}
