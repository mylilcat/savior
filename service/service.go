package service

import (
	saviorLog "github.com/mylilcat/savior/log"
	"sync"
)

type Service struct {
	name      string
	manager   *Manager
	wgManager sync.WaitGroup
}

// NewService creates a service with a nonempty name. Each registered name must be unique.
// NewService 创建服务，名称不能为空，注册时名称必须唯一。
func NewService(name string) *Service {
	if name == "" {
		panic("service name empty")
	}
	s := new(Service)
	s.name = name
	s.manager = NewManager()
	return s
}

// RegisterActorFunction registers a function by name for synchronous and asynchronous calls.
// RegisterActorFunction 按名称注册函数，供同步和异步调用。
func (s *Service) RegisterActorFunction(name string, function any) {
	s.manager.actor.RegisterFunction(name, function)
}

// SetInitFunc registers a startup callback, for example to load leaderboard data.
// SetInitFunc 设置启动时执行的初始化回调，例如加载排行榜数据。
func (s *Service) SetInitFunc(fun func()) {
	s.manager.initializer.initFunc = fun
}

// SetDestroyFunc registers a shutdown callback. Finish saving data before returning.
// SetDestroyFunc 设置停服时执行的销毁回调。请在回调返回前完成数据保存。
func (s *Service) SetDestroyFunc(fun func()) {
	s.manager.finalizer.destroyFunc = fun
}

func makeTask(funcName string, needResult bool, args []any) *taskInfo {
	task := new(taskInfo)
	task.functionName = funcName
	task.args = args
	if needResult {
		task.resultChan = make(chan []any)
	}
	return task
}

type taskInfo struct {
	functionName string
	args         []any
	resultChan   chan []any
}

// AsyncCall submits a task without waiting for execution. A full worker queue drops the task.
// AsyncCall 提交任务后不等待执行，所选工作协程的队列已满时会丢弃任务。
func AsyncCall(serviceName string, funcName string, args ...any) {
	targetActor := getServiceActor(serviceName)
	if targetActor == nil {
		saviorLog.Print("service not exist: %s", serviceName)
		return
	}
	task := makeTask(funcName, false, args)
	targetActor.send(task)
}

// Call waits for the registered function to finish and discards its results. Never call the same service synchronously from one of its workers, as this can deadlock.
// Call 同步等待注册函数执行完毕并忽略返回值。同一服务的工作协程内禁止同步调用自身服务，否则可能死锁。
func Call(serviceName string, funcName string, args ...any) {
	targetActor := getServiceActor(serviceName)
	if targetActor == nil {
		saviorLog.Print("service not exist: %s", serviceName)
		return
	}
	task := makeTask(funcName, true, args)
	targetActor.send(task)
	<-task.resultChan
}

// Call1 waits for one result. Calling the same service synchronously can deadlock.
// Call1 同步等待一个返回值。与 Call 一样，禁止在同一服务内同步自调用。
func Call1[R any](serviceName string, funcName string, args ...any) (r R) {
	targetActor := getServiceActor(serviceName)
	if targetActor == nil {
		saviorLog.Print("service not exist: %s", serviceName)
		return
	}
	task := makeTask(funcName, true, args)
	targetActor.send(task)
	result := <-task.resultChan
	r = result[0].(R)
	return
}

// Call2 waits for two results. Calling the same service synchronously can deadlock.
// Call2 同步等待两个返回值。与 Call 一样，禁止在同一服务内同步自调用。
func Call2[R1 any, R2 any](serviceName string, funcName string, args ...any) (r1 R1, r2 R2) {
	targetActor := getServiceActor(serviceName)
	if targetActor == nil {
		saviorLog.Print("service not exist: %s", serviceName)
		return
	}
	task := makeTask(funcName, true, args)
	targetActor.send(task)
	results := <-task.resultChan
	r1, r2 = results[0].(R1), results[1].(R2)
	return
}

// Call3 waits for three results. Calling the same service synchronously can deadlock.
// Call3 同步等待三个返回值。与 Call 一样，禁止在同一服务内同步自调用。
func Call3[R1 any, R2 any, R3 any](serviceName string, funcName string, args ...any) (r1 R1, r2 R2, r3 R3) {
	targetActor := getServiceActor(serviceName)
	if targetActor == nil {
		saviorLog.Print("service not exist: %s", serviceName)
		return
	}
	task := makeTask(funcName, true, args)
	targetActor.send(task)
	results := <-task.resultChan
	r1, r2, r3 = results[0].(R1), results[1].(R2), results[2].(R3)
	return
}

// Call4 waits for four results. Calling the same service synchronously can deadlock.
// Call4 同步等待四个返回值。与 Call 一样，禁止在同一服务内同步自调用。
func Call4[R1 any, R2 any, R3 any, R4 any](serviceName string, funcName string, args ...any) (r1 R1, r2 R2, r3 R3, r4 R4) {
	targetActor := getServiceActor(serviceName)
	if targetActor == nil {
		saviorLog.Print("service not exist: %s", serviceName)
		return
	}
	task := makeTask(funcName, true, args)
	targetActor.send(task)
	results := <-task.resultChan
	r1, r2, r3, r4 = results[0].(R1), results[1].(R2), results[2].(R3), results[3].(R4)
	return
}

// Call5 waits for five results. Calling the same service synchronously can deadlock.
// Call5 同步等待五个返回值。与 Call 一样，禁止在同一服务内同步自调用。
func Call5[R1 any, R2 any, R3 any, R4 any, R5 any](serviceName string, funcName string, args ...any) (r1 R1, r2 R2, r3 R3, r4 R4, r5 R5) {
	targetActor := getServiceActor(serviceName)
	if targetActor == nil {
		saviorLog.Print("service not exist: %s", serviceName)
		return
	}
	task := makeTask(funcName, true, args)
	targetActor.send(task)
	results := <-task.resultChan
	r1, r2, r3, r4, r5 = results[0].(R1), results[1].(R2), results[2].(R3), results[3].(R4), results[4].(R5)
	return
}
