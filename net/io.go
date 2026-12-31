package net

import (
	saviorLog "github.com/mylilcat/savior/log"
	"sync/atomic"
	"time"
)

// worker manages one connection's sender and receiver.
// worker 管理单条连接的发送和接收协程。
type worker struct {
	sender   *sender
	receiver *receiver
}

type wsWorker struct {
}

func newIOWorker(c Connection) *worker {
	return &worker{sender: newSender(c), receiver: newReceiver()}
}

// Start I/O only after the server has counted and registered the connection.
// 服务端完成连接计数和登记后才能启动收发协程。
func (ioWorker *worker) start(c Connection, handler *Handler) {
	go ioWorker.sender.senderRunning(c)
	go ioWorker.receiver.receiverRunning(c, handler.OnRead)
}

type receiver struct {
	lastReadTime time.Time
}

func newReceiver() *receiver {
	r := new(receiver)
	r.lastReadTime = time.Now()
	return r
}

// receiverRunning reads the next chunk only after the current callback returns.
// receiverRunning 等待当前回调返回后再读取下一段数据。
func (r *receiver) receiverRunning(c Connection, onRead func(conn Connection, data []byte)) {
	for {
		if !c.IsConnected() {
			break
		}
		buf := make([]byte, 4096)
		n, err := c.Read(buf)
		if err != nil {
			saviorLog.Print("receive err: %v", err)
			break
		}
		if onRead != nil {
			onRead(c, buf[:n])
		}
		r.lastReadTime = time.Now()
	}
	c.Close()
}

type sender struct {
	conn          Connection
	sendChan      chan []byte
	stopped       atomic.Bool
	lastWriteTime time.Time
}

func newSender(c Connection) *sender {
	s := new(sender)
	s.conn = c
	s.sendChan = make(chan []byte, 100)
	s.lastWriteTime = time.Now()
	return s
}

func (s *sender) senderRunning(c Connection) {
	defer func() {
		s.stopped.Store(true)
		s.drainSendChan()
	}()

	for bytes := range s.sendChan {
		if bytes == nil {
			break
		}
		if !c.IsConnected() {
			break
		}
		// Each connection writes serially so a slow peer blocks only its own sender.
		// 每条连接独立串行写入，慢连接只会阻塞自己的发送协程。
		if _, err := s.conn.Write(bytes); err != nil {
			s.conn.Close()
			return
		}
		s.lastWriteTime = time.Now()
	}
	// Close uses nil to wake the sender. Concurrent calls to Send may still enqueue data, so leave the channel open.
	// Close 用 nil 唤醒发送协程。并发的 Send 仍可能入队，因此保留通道开启状态。
	c.Close()
}

func (s *sender) drainSendChan() {
	for {
		select {
		case <-s.sendChan:
		default:
			return
		}
	}
}

func (s *sender) send(data []byte) {
	select {
	case s.sendChan <- data:
		// Send may pass the connection check before shutdown but enqueue after the sender exits.
		// Send 可能在断开前通过连接检查，直到发送协程退出后才入队。
		if s.stopped.Load() {
			s.drainSendChan()
		}
	default:
		saviorLog.Print("send channel is full, sender: %v, addr: %v", s.conn.GetId(), s.conn.GetRemoteAddr())
	}
}
