package fsm

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	saviorLog "github.com/mylilcat/savior/log"
	"github.com/mylilcat/savior/util"
)

// State defines callbacks and transitions for one machine. Use GetEnterTimestamp for concurrent reads.
// State 定义单个状态机的回调与转换规则。跨协程读取进入时间请用 GetEnterTimestamp。
type State struct {
	// Name identifies the state.
	// Name 是状态名称。
	Name string
	// EnterTimestamp records when the machine entered this state, in Unix seconds or milliseconds.
	// EnterTimestamp 记录进入该状态时的 Unix 时间戳，单位为秒或毫秒。
	EnterTimestamp int64
	// onEnter runs when the machine enters this state.
	// onEnter 在进入该状态时执行。
	onEnter func()
	// onExecute runs on each update while this state is active.
	// onExecute 在该状态生效期间的每次更新中执行。
	onExecute func()
	// onExit runs before a transition to another state.
	// onExit 在状态转换前执行。
	onExit func()
	// transitions lists the rules in evaluation order.
	// transitions 按判断顺序保存转换规则。
	transitions []*Transition
}

// NewState creates a state with the given name.
// NewState 创建指定名称的状态。
func NewState(name string) *State {
	return &State{
		Name:        name,
		transitions: []*Transition{},
	}
}

// SetOnEnter registers the callback for entering this state.
// SetOnEnter 设置进入该状态时的回调。
func (s *State) SetOnEnter(f func()) {
	s.onEnter = f
}

// SetOnExist is an alias for SetOnExit retained for backward compatibility.
// SetOnExist 是为兼容旧代码保留的 SetOnExit 别名。
func (s *State) SetOnExist(f func()) {
	s.SetOnExit(f)
}

// GetEnterTimestamp atomically reads the time of the most recent entry.
// GetEnterTimestamp 以原子方式读取最近一次进入该状态的时间戳。
func (s *State) GetEnterTimestamp() int64 {
	return atomic.LoadInt64(&s.EnterTimestamp)
}

// SetOnExit registers the callback that runs before a state transition.
// SetOnExit 设置状态转换前的退出回调。
func (s *State) SetOnExit(f func()) {
	s.onExit = f
}

// SetOnExecute registers the callback for each update in this state.
// SetOnExecute 设置当前状态每次更新时的回调。
func (s *State) SetOnExecute(f func()) {
	s.onExecute = f
}

// AddTransitions appends rules in priority order. The first matching rule wins.
// AddTransitions 按传入顺序追加规则，每次更新只采用首个满足条件的规则。
func (s *State) AddTransitions(t ...*Transition) {
	for _, transition := range t {
		s.transitions = append(s.transitions, transition)
	}
}

// NewTransition creates a transition to nextState.
// NewTransition 创建一条指向 nextState 的转换规则。
func NewTransition(nextState *State) *Transition {
	return &Transition{
		nextState: nextState,
	}
}

// Transition pairs a target state with a condition.
// Transition 定义目标状态和转换条件。
type Transition struct {
	// nextState is the target of this transition.
	// nextState 是转换的目标状态。
	nextState *State
	// isCanBeConverted reports whether the transition can occur.
	// isCanBeConverted 判断当前是否满足转换条件。
	isCanBeConverted func() bool
}

// SetConvertCondition sets the condition for this transition.
// SetConvertCondition 设置这条规则的转换条件。
func (t *Transition) SetConvertCondition(f func() bool) {
	t.isCanBeConverted = f
}

// Each run has its own ticker and stop signal so a restart cannot revive a stopped run.
// 每次启动都使用独立的定时器和停止信号，防止重启时旧循环继续运行。
type run struct {
	ticker  *time.Ticker
	stop    chan struct{}
	seconds bool
}

// FiniteStateMachine executes its callbacks serially.
// FiniteStateMachine 串行执行自身的回调。
type FiniteStateMachine struct {
	currentState atomic.Pointer[State]
	active       atomic.Pointer[run]
	lock         sync.Mutex
	// driving indicates that initial entry or the update loop is handling callbacks.
	// driving 表示首次进入流程或更新循环正在负责执行回调。
	driving  bool
	interval time.Duration
	seconds  bool
}

// NewFiniteStateMachine creates a machine with the given initial state. Configure callbacks and transitions before Start. Give each machine its own states.
// NewFiniteStateMachine 用指定的初始状态创建状态机。请在 Start 前配置回调和转换规则，不同状态机应使用各自的状态对象。
func NewFiniteStateMachine(initialState *State) *FiniteStateMachine {
	if initialState == nil {
		panic("fsm initial state is nil")
	}
	f := &FiniteStateMachine{interval: 15 * time.Millisecond}
	f.currentState.Store(initialState)
	return f
}

// CurrentState returns the current state.
// CurrentState 返回当前状态。
func (f *FiniteStateMachine) CurrentState() *State {
	return f.currentState.Load()
}

// IsRunning reports whether the machine is active.
// IsRunning 返回状态机是否正在运行。
func (f *FiniteStateMachine) IsRunning() bool {
	return f.active.Load() != nil
}

// SetPeriodAndUnit sets the next run's update interval. The default and minimum are 15 ms. Entry timestamps use Unix seconds for time.Second and milliseconds otherwise.
// SetPeriodAndUnit 设置下次启动时的更新间隔，默认值和最小值均为 15 毫秒。单位为 time.Second 时，进入时间戳用 Unix 秒表示，其余情况用毫秒。
func (f *FiniteStateMachine) SetPeriodAndUnit(period int64, unit time.Duration) {
	if !util.IsTimeUnitValid(unit) {
		panic("fsm unit is invalid")
	}
	if period == 0 {
		period = 1
	}
	if period < 0 || period > int64((1<<63-1)/unit) {
		panic("fsm period is invalid")
	}
	f.lock.Lock()
	f.interval = max(15*time.Millisecond, time.Duration(period)*unit)
	f.seconds = unit == time.Second
	f.lock.Unlock()
}

// Start enters the current state. If a previous run is exiting, its loop handles the restart after the active callback returns.
// Start 进入当前状态。若上一次运行尚未结束，原更新循环会在当前回调返回后接管重启。
func (f *FiniteStateMachine) Start() {
	f.lock.Lock()
	if f.active.Load() != nil {
		f.lock.Unlock()
		return
	}
	r := &run{ticker: time.NewTicker(f.interval), stop: make(chan struct{}), seconds: f.seconds}
	f.active.Store(r)
	if f.driving {
		f.lock.Unlock()
		return
	}
	f.driving = true
	f.lock.Unlock()

	// Run the initial entry callback synchronously without holding the lock.
	// 同步执行首次进入回调，调用期间不持有锁。
	f.initialEnter(r)
	go f.loop(r)
}

// Stop can be called repeatedly or from a callback. It returns without waiting for a running callback.
// Stop 支持重复调用，也可在回调内调用。它不会等待正在执行的回调结束。
func (f *FiniteStateMachine) Stop() {
	f.lock.Lock()
	f.stopLocked(f.active.Load())
	f.lock.Unlock()
}

func (f *FiniteStateMachine) stopLocked(r *run) {
	if r != nil && f.active.Load() == r {
		f.active.Store(nil)
		r.ticker.Stop()
		close(r.stop)
	}
}

func (f *FiniteStateMachine) loop(r *run) {
	for {
		select {
		case <-r.ticker.C:
			f.update(r)
		case <-r.stop:
			f.lock.Lock()
			r = f.active.Load()
			if r == nil {
				f.driving = false
				f.lock.Unlock()
				return
			}
			f.lock.Unlock()
			f.initialEnter(r)
		}
	}
}

func (f *FiniteStateMachine) enter(r *run, state *State) {
	now := time.Now()
	ts := now.UnixMilli()
	if r.seconds {
		ts = now.Unix()
	}
	atomic.StoreInt64(&state.EnterTimestamp, ts)
	f.currentState.Store(state)
	if state.onEnter != nil {
		state.onEnter()
	}
}

func logPanic(v any) {
	buf := make([]byte, 1024)
	n := runtime.Stack(buf, false)
	saviorLog.Print("FiniteStateMachine callback panicked: %v\nStack trace:\n%s", v, buf[:n])
}

func (f *FiniteStateMachine) initialEnter(r *run) {
	defer func() {
		if v := recover(); v != nil {
			// Stop this run's ticker if the entry callback panics.
			// 若进入回调发生 panic，停止本次运行的定时器。
			f.lock.Lock()
			f.stopLocked(r)
			f.lock.Unlock()
			logPanic(v)
		}
	}()
	if f.active.Load() == r {
		f.enter(r, f.CurrentState())
	}
}

func (f *FiniteStateMachine) update(r *run) {
	defer func() {
		if v := recover(); v != nil {
			logPanic(v)
		}
	}()
	state := f.CurrentState()
	for _, tr := range state.transitions {
		if f.active.Load() != r {
			return
		}
		if tr == nil || tr.nextState == nil || tr.isCanBeConverted == nil || !tr.isCanBeConverted() {
			continue
		}
		if f.active.Load() != r {
			return
		}
		if state.onExit != nil {
			state.onExit()
		}
		if f.active.Load() != r {
			return
		}
		state = tr.nextState
		f.enter(r, state)
		break
	}
	if state.onExecute != nil && f.active.Load() == r {
		state.onExecute()
	}
}
