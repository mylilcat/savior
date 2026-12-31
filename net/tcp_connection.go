package net

import (
	"net"
	"sync/atomic"
	"time"
)

type TCPConnection struct {
	id              any
	conn            net.Conn
	ioWorker        *worker
	isConnected     atomic.Bool
	closeNotifyChan chan *TCPConnection
}

func NewTCPConnection(conn net.Conn, closeNotifyChan chan *TCPConnection) *TCPConnection {
	tcp := new(TCPConnection)
	tcp.conn = conn
	tcp.closeNotifyChan = closeNotifyChan
	tcp.isConnected.Store(true)
	tcp.ioWorker = newIOWorker(tcp)
	return tcp
}

func (t *TCPConnection) GetId() any {
	return t.id
}

func (t *TCPConnection) SetId(id any) {
	t.id = id
}

func (t *TCPConnection) IsConnected() bool {
	return t.isConnected.Load()
}

func (t *TCPConnection) Close() {
	if !t.isConnected.CompareAndSwap(true, false) {
		return
	}
	t.conn.Close()
	select {
	case t.ioWorker.sender.sendChan <- nil:
	default:
	}
	if t.closeNotifyChan != nil {
		t.closeNotifyChan <- t
	}
}

func (t *TCPConnection) Read(b []byte) (n int, err error) {
	return t.conn.Read(b)
}

func (t *TCPConnection) Write(b []byte) (n int, err error) {
	return t.conn.Write(b)
}

func (t *TCPConnection) Send(b []byte) {
	if t.IsConnected() {
		t.ioWorker.sender.send(b)
	}
}

func (t *TCPConnection) GetLastReadTime() time.Time {
	return t.ioWorker.receiver.lastReadTime
}

func (t *TCPConnection) GetLastWriteTime() time.Time {
	return t.ioWorker.sender.lastWriteTime
}

func (t *TCPConnection) GetRemoteAddr() net.Addr {
	return t.conn.RemoteAddr()
}
