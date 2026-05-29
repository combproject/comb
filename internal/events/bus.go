package events

import (
	"sync"
	"time"
)

// Type matches Docker event types.
type Type string

const (
	TypeContainer Type = "container"
	TypeImage     Type = "image"
	TypeNetwork   Type = "network"
	TypeVolume    Type = "volume"
	TypeNode      Type = "node"
	TypeService   Type = "service"
)

// Action matches Docker event actions.
type Action string

const (
	ActionCreate  Action = "create"
	ActionStart   Action = "start"
	ActionStop    Action = "stop"
	ActionDie     Action = "die"
	ActionDestroy Action = "destroy"
	ActionPull    Action = "pull"
	ActionTag     Action = "tag"
	ActionDelete  Action = "delete"
	ActionCommit  Action = "commit"
	ActionExport  Action = "export"
)

type Event struct {
	Type   Type
	Action Action
	ID     string
	Time   time.Time
	Attrs  map[string]string
}

type Bus struct {
	mu          sync.RWMutex
	subscribers map[uint64]chan Event
	nextID      uint64
}

func NewBus() *Bus {
	return &Bus{
		subscribers: make(map[uint64]chan Event),
	}
}

func (b *Bus) Subscribe() (uint64, <-chan Event) {
	ch := make(chan Event, 64)
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.subscribers[id] = ch
	b.mu.Unlock()
	return id, ch
}

func (b *Bus) Unsubscribe(id uint64) {
	b.mu.Lock()
	if ch, ok := b.subscribers[id]; ok {
		delete(b.subscribers, id)
		close(ch)
	}
	b.mu.Unlock()
}

func (b *Bus) Publish(e Event) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subscribers {
		select {
		case ch <- e:
		default:
		}
	}
}
