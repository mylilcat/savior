package net

import (
	"github.com/mylilcat/savior/timer"
	"github.com/mylilcat/savior/util"
	"sync"
	"time"
)

type IdleMonitor struct {
	// ReadIdle sets the read idle threshold. Zero disables read checks.
	// ReadIdle 设置读空闲阈值，设为 0 时不检查读空闲。
	ReadIdle int64

	// WriteIdle sets the write idle threshold. Zero disables write checks.
	// WriteIdle 设置写空闲阈值，设为 0 时不检查写空闲。
	WriteIdle int64

	// Unit applies to both thresholds. Use time.Microsecond, time.Millisecond, time.Second, time.Minute or time.Hour.
	// Unit 是两个阈值共用的时间单位，支持微秒、毫秒、秒、分钟和小时。
	Unit time.Duration
}

// idleMonitoring checks connections at the shorter of the enabled idle thresholds.
// idleMonitoring 取已启用的空闲阈值中的较小值作为检查周期。
func (i *IdleMonitor) idleMonitoring(connections *sync.Map, onIdle func(connection Connection)) {
	if i == nil {
		return
	}
	if !util.IsTimeUnitValid(i.Unit) {
		return
	}
	var period int64
	switch {
	case i.ReadIdle <= 0:
		period = i.WriteIdle
	case i.WriteIdle <= 0:
		period = i.ReadIdle
	default:
		period = min(i.ReadIdle, i.WriteIdle)
	}
	if period <= 0 {
		return
	}

	idleTimer := timer.NewTimer(period, i.Unit, 1)
	idleTimer.Start()
	idleTimer.AddTask(func() {
		connections.Range(func(key, value any) bool {
			conn := value.(Connection)
			if i.ReadIdle > 0 && conn.GetLastReadTime().Add(time.Duration(i.ReadIdle)*i.Unit).Before(time.Now()) {
				if onIdle != nil {
					onIdle(conn)
				}
				return true
			}
			if i.WriteIdle > 0 && conn.GetLastWriteTime().Add(time.Duration(i.WriteIdle)*i.Unit).Before(time.Now()) {
				if onIdle != nil {
					onIdle(conn)
				}
				return true
			}
			return true
		})
	}, period, timer.IntervalTask)
}
