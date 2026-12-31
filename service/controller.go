package service

import (
	saviorLog "github.com/mylilcat/savior/log"
	"sync"
)

var services = make(map[string]*Service)
var serviceList []*Service
var lock sync.Mutex

func getServiceActor(name string) *actor {
	if service, ok := services[name]; ok {
		return service.manager.actor
	}
	return nil
}

// Register adds a service to the process-wide registry. Duplicate names cause a panic.
// Register 将服务加入进程全局注册表，名称重复会触发 panic。
func Register(service *Service) {
	if _, ok := services[service.name]; ok {
		panic("[SAVIOR] service name repeated")
	}
	services[service.name] = service
	serviceList = append(serviceList, service)
	saviorLog.Print("service register, name: %s", service.name)
}

// ServicesRun starts all worker pools before running initializers in registration order.
// ServicesRun 启动所有工作协程池后，按注册顺序执行初始化回调。
func ServicesRun() {
	lock.Lock()
	defer lock.Unlock()
	for _, service := range serviceList {
		if service.manager.running {
			continue
		}
		service.manager.run()
	}
	for _, service := range serviceList {
		if service.manager.initializer.initFunc != nil && !service.manager.initializer.executed {
			service.manager.initializer.initFunc()
			service.manager.initializer.executed = true
		}
	}
}

// ServicesStop stops worker pools in registration order, then runs finalizers in reverse order.
// ServicesStop 按注册顺序停止工作协程池，随后按注册逆序执行销毁回调。
func ServicesStop() {
	lock.Lock()
	defer lock.Unlock()
	for _, service := range serviceList {
		if !service.manager.running {
			continue
		}
		service.manager.stop()
	}
	// Once all workers have exited, tear down services in reverse order so dependencies outlive their users.
	// 所有工作协程退出后，按注册逆序销毁服务，让先注册的依赖最后释放。
	for i := len(serviceList) - 1; i >= 0; i-- {
		service := serviceList[i]
		if service.manager.finalizer.destroyFunc != nil && !service.manager.finalizer.executed {
			service.manager.finalizer.destroyFunc()
			service.manager.finalizer.executed = true
		}
	}
}
