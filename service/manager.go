package service

type Manager struct {
	actor       *actor
	initializer *initializer
	finalizer   *finalizer
	running     bool
}

type initializer struct {
	initFunc func()
	executed bool
}

type finalizer struct {
	destroyFunc func()
	executed    bool
}

func NewManager() *Manager {
	manager := new(Manager)
	manager.actor = NewActor()
	manager.initializer = new(initializer)
	manager.finalizer = new(finalizer)
	return manager
}

func (m *Manager) run() {
	m.actor.run()
	m.running = true
}

func (m *Manager) stop() {
	m.actor.stop()
	m.running = false
}
