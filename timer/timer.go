package timer

import (
	"reflect"
	"runtime"
	"sync"
	"time"

	saviorLog "github.com/mylilcat/savior/log"
	"github.com/mylilcat/savior/util"
)

const (
	DelayTask int = iota
	IntervalTask
)

type task struct {
	id       any
	f        func()
	delay    time.Duration
	interval bool
	// deadline is the time until expiry measured from the start of this run.
	// deadline 是到期时刻相对于本次启动时间的偏移量。
	deadline   time.Duration
	pos        int
	prev, next *task
}

type Timer struct {
	period time.Duration
	unit   time.Duration
	slots  []*task

	// The lock protects scheduling, cancellation and interval rescheduling. Callbacks run outside the lock.
	// 调度、取消和周期任务的重新安排共用一把锁。回调在锁外执行。
	lock   sync.Mutex
	ticker *time.Ticker
	// stop is nil before the first Start. Each run gets a new channel.
	// 首次 Start 前 stop 为 nil，每次启动都会创建新的停止通道。
	stop       chan struct{}
	origin     time.Time
	cursor     int64
	idTasksMap map[any]map[*task]struct{}
}

const maxDuration = time.Duration(1<<63 - 1)

func duration(n int64, unit time.Duration) time.Duration {
	if n > int64(maxDuration/unit) {
		return maxDuration
	}
	return time.Duration(n) * unit
}

// NewTimer creates a timing wheel. The tick period and task delays use the same unit. The minimum period in milliseconds is 15. A nonpositive slot count defaults to 60.
// NewTimer 创建时间轮。步长和任务延时使用相同单位。选择毫秒时步长最小为 15，槽位数不大于 0 时默认使用 60 个槽位。
func NewTimer(period int64, unit time.Duration, slotNum int) *Timer {
	if !util.IsTimeUnitValid(unit) {
		panic("[SAVIOR] timer unit is invalid")
	}
	if period <= 0 {
		period = 1
	}
	if unit == time.Millisecond && period < 15 {
		period = 15
	}
	if slotNum <= 0 {
		slotNum = 60
	}
	return &Timer{
		period:     duration(period, unit),
		unit:       unit,
		slots:      make([]*task, slotNum),
		idTasksMap: make(map[any]map[*task]struct{}),
	}
}

// AddTask schedules a one-shot task by default. IntervalTask waits for the callback to finish before counting down again. Tasks added after Stop are ignored until the next Start.
// AddTask 默认添加一次性任务。IntervalTask 在回调结束后重新计时。Stop 后到下次 Start 之间添加的任务会被忽略。
func (t *Timer) AddTask(f func(), delayTime int64, typ ...any) {
	t.addTask(nil, f, delayTime, typ...)
}

// AddTaskWithID groups tasks for cancellation. A nil ID leaves the task ungrouped.
// AddTaskWithID 按 ID 对任务分组，便于批量取消。ID 为 nil 时不分组。
func (t *Timer) AddTaskWithID(id any, f func(), delayTime int64, typ ...any) {
	if id != nil && !validID(id) {
		return
	}
	t.addTask(id, f, delayTime, typ...)
}

// Reject keys such as NaN that do not equal themselves and cannot be looked up for deletion.
// 排除 NaN 等与自身不相等的键，否则无法按键查找并删除任务。
func validID(id any) bool {
	if !reflect.ValueOf(id).Comparable() || id != id {
		saviorLog.Print("[SAVIOR] invalid timer id type %T", id)
		return false
	}
	return true
}

func (t *Timer) addTask(id any, f func(), delayTime int64, typ ...any) {
	if f == nil {
		return
	}
	delay := duration(max(delayTime, 1), t.unit)
	interval := len(typ) > 0 && typ[0] == IntervalTask

	t.lock.Lock()
	defer t.lock.Unlock()
	if t.stop != nil && t.ticker == nil {
		return
	}
	tsk := &task{id: id, f: f, delay: delay, interval: interval}
	t.schedule(tsk)
	if id != nil {
		set := t.idTasksMap[id]
		if set == nil {
			set = make(map[*task]struct{})
			t.idTasksMap[id] = set
		}
		set[tsk] = struct{}{}
	}
}

// schedule requires the lock. Delays set before the first Start count from startup.
// 调用 schedule 时须持有锁。首次 Start 前设置的延时从启动时开始计算。
func (t *Timer) schedule(tsk *task) {
	offset := tsk.delay
	if t.ticker != nil {
		elapsed := time.Since(t.origin)
		offset = elapsed + min(tsk.delay, maxDuration-elapsed)
	}
	// Check the slot at or just before expiry and batch any rechecks within the tick.
	// 在到期时或到期前一个步长内检查槽位，合并同一步长内的复查。
	tsk.deadline = offset
	target := max(t.cursor+1, int64(offset/t.period))
	tsk.pos = int(target % int64(len(t.slots)))
	// Link tasks directly to avoid allocating separate list nodes.
	// 直接连接任务对象，避免为链表节点额外分配内存。
	tsk.next = t.slots[tsk.pos]
	if tsk.next != nil {
		tsk.next.prev = tsk
	}
	t.slots[tsk.pos] = tsk
}

// unlink removes a queued task in O(1). A dispatched interval task keeps its ID entry with pos set to -1 until completion or cancellation.
// unlink 以 O(1) 时间移除排队任务。已派发的周期任务将 pos 设为 -1，在回调完成或任务取消前保留 ID 索引。
func (t *Timer) unlink(tsk *task) {
	if tsk.prev != nil {
		tsk.prev.next = tsk.next
	} else {
		t.slots[tsk.pos] = tsk.next
	}
	if tsk.next != nil {
		tsk.next.prev = tsk.prev
	}
	tsk.next, tsk.prev = nil, nil
	tsk.pos = -1
}

// Cancel removes tasks with the given ID. Dispatched callbacks may still run, but cancelled intervals will not repeat.
// Cancel 移除指定 ID 下的任务。已派发的回调仍可能执行，取消的周期任务不会再次调度。
func (t *Timer) Cancel(id any) {
	if id == nil || !validID(id) {
		return
	}
	t.lock.Lock()
	defer t.lock.Unlock()
	for tsk := range t.idTasksMap[id] {
		if tsk.pos >= 0 {
			t.unlink(tsk)
		}
	}
	delete(t.idTasksMap, id)
}

// Start starts the wheel. Tasks queued before the first Start are retained. Restarting after Stop begins a fresh run.
// Start 启动时间轮，保留首次启动前添加的任务。Stop 后再次启动会开始新一轮调度。
func (t *Timer) Start() {
	t.lock.Lock()
	defer t.lock.Unlock()
	if t.ticker != nil {
		return
	}
	t.origin = time.Now()
	t.cursor = 0
	t.stop = make(chan struct{})
	t.ticker = time.NewTicker(t.period)
	go t.run(t.ticker, t.stop)
}

func (t *Timer) run(ticker *time.Ticker, stop chan struct{}) {
	var retry *time.Timer
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			due := t.tick(stop, false)
			if due.IsZero() {
				continue
			}
			// Share one wake-up for tasks due within this tick.
			// 同一步长内到期的任务共用一次额外唤醒。
			if delay := time.Until(due); delay > 0 {
				if retry == nil {
					retry = time.NewTimer(delay)
				} else {
					retry.Reset(delay)
				}
				select {
				case <-stop:
					retry.Stop()
					return
				case <-retry.C:
				}
			}
			t.tick(stop, true)
		}
	}
}

// Stop clears pending tasks on a running wheel. It can be called from a callback and does not wait for callbacks to finish.
// Stop 清理运行中时间轮的待执行任务。可在回调内调用，不等待回调结束。
func (t *Timer) Stop() {
	t.lock.Lock()
	defer t.lock.Unlock()
	if t.ticker == nil {
		return
	}
	t.ticker.Stop()
	t.ticker = nil
	close(t.stop)
	clear(t.slots)
	t.idTasksMap = make(map[any]map[*task]struct{})
}

func (t *Timer) tick(stop chan struct{}, recheck bool) time.Time {
	t.lock.Lock()
	if t.stop != stop || t.ticker == nil {
		t.lock.Unlock()
		return time.Time{}
	}
	now := time.Since(t.origin)
	n := int64(len(t.slots))
	elapsed := int64(now / t.period)
	// After missed ticks, visit each affected slot at most once.
	// 若错过多个时钟信号，每个受影响的槽位最多检查一次。
	first := max(t.cursor+1, elapsed-n+1)
	if recheck {
		first, elapsed = t.cursor, t.cursor
	}
	var ready *task
	var retryAt time.Time
	for i := first; i <= elapsed; i++ {
		for tsk := t.slots[i%n]; tsk != nil; {
			next := tsk.next
			if tsk.deadline <= now {
				t.unlink(tsk)
				if tsk.id != nil && !tsk.interval {
					set := t.idTasksMap[tsk.id]
					delete(set, tsk)
					if len(set) == 0 {
						delete(t.idTasksMap, tsk.id)
					}
				}
				tsk.next = ready
				ready = tsk
			} else if !recheck && i == elapsed && int64(tsk.deadline/t.period) == elapsed {
				// Recheck this slot at its latest deadline within the tick to avoid waiting a full revolution.
				// 在当前步长内最晚的到期时刻复查此槽位，避免任务多等一整圈。
				if due := t.origin.Add(tsk.deadline); due.After(retryAt) {
					retryAt = due
				}
			}
			tsk = next
		}
	}
	t.cursor = elapsed
	t.lock.Unlock()
	for ready != nil {
		tsk := ready
		ready = tsk.next
		tsk.next = nil
		go t.execute(tsk, stop)
	}
	return retryAt
}

func (t *Timer) execute(tsk *task, stop chan struct{}) {
	select {
	case <-stop:
		return
	default:
	}
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 1024)
			n := runtime.Stack(buf, false)
			saviorLog.Print("timer goroutine panicked: %v\nStack trace:\n%s", r, buf[:n])
		}
		if tsk.interval {
			t.lock.Lock()
			defer t.lock.Unlock()
			if t.ticker == nil || t.stop != stop {
				return
			}
			if tsk.id != nil {
				if _, ok := t.idTasksMap[tsk.id][tsk]; !ok {
					return
				}
			}
			t.schedule(tsk)
		}
	}()
	tsk.f()
}
