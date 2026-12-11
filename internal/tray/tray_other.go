//go:build !windows && !darwin

package tray

type Callbacks struct {
	IsConnected   func() bool
	OnShow        func()
	OnToggleProxy func()
	OnEmergency   func()
	OnQuit        func()
}

type Manager struct{}

func New(_ Callbacks) *Manager { return &Manager{} }
func (m *Manager) Start()      {}
func (m *Manager) Stop()       {}
func (m *Manager) SetTheme(_ string) {}
