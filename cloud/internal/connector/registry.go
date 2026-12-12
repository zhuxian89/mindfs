package connector

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var ErrNodeOffline = errors.New("node offline")

type RelaySession interface {
	Open(context.Context) (net.Conn, error)
	Close() error
}

type gatewaySession struct {
	RelaySession
	instance string
	ws       *websocket.Conn
}

// Target the selected process even if the device reconnects while the dialog is open.
func (r *Registry) RestartGateway(nodeID, instance string) error {
	r.mu.RLock()
	gateway, ok := r.sessions[nodeID].session.(*gatewaySession)
	r.mu.RUnlock()
	if !ok || gateway.instance != instance {
		return ErrNodeOffline
	}
	frame := websocket.FormatCloseMessage(4101, "restart-gateway:"+instance)
	return gateway.ws.WriteControl(websocket.CloseMessage, frame, time.Now().Add(5*time.Second))
}

type NodePresence struct {
	GatewayInstance string
	NodeID          string
	ConnectionID    string
	Online          bool
	ConnectedAt     time.Time
}

type registryEntry struct {
	connectionID string
	connectedAt  time.Time
	session      RelaySession
}

type SessionRegistry interface {
	Register(string, string, RelaySession) RelaySession
	Unregister(string, string)
	Disconnect(string) error
	OpenStream(context.Context, string) (net.Conn, error)
	Status(string) NodePresence
}

type Registry struct {
	mu       sync.RWMutex
	sessions map[string]registryEntry
}

func NewSessionRegistry() *Registry {
	return &Registry{sessions: make(map[string]registryEntry)}
}

func (r *Registry) Register(nodeID, connectionID string, session RelaySession) RelaySession {
	r.mu.Lock()
	previous := r.sessions[nodeID]
	r.sessions[nodeID] = registryEntry{
		connectionID: connectionID,
		connectedAt:  time.Now().UTC(),
		session:      session,
	}
	r.mu.Unlock()
	return previous.session
}

func (r *Registry) Unregister(nodeID, connectionID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.sessions[nodeID]
	if ok && current.connectionID == connectionID {
		delete(r.sessions, nodeID)
	}
}

func (r *Registry) Disconnect(nodeID string) error {
	r.mu.Lock()
	entry, ok := r.sessions[nodeID]
	if ok {
		delete(r.sessions, nodeID)
	}
	r.mu.Unlock()
	if !ok || entry.session == nil {
		return nil
	}
	return entry.session.Close()
}

func (r *Registry) OpenStream(ctx context.Context, nodeID string) (net.Conn, error) {
	r.mu.RLock()
	entry, ok := r.sessions[nodeID]
	r.mu.RUnlock()
	if !ok || entry.session == nil {
		return nil, ErrNodeOffline
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := entry.session.Open(ctx)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return conn, err
}

func (r *Registry) Status(nodeID string) NodePresence {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.sessions[nodeID]
	if !ok {
		return NodePresence{NodeID: nodeID}
	}
	var instance string
	if gateway, ok := entry.session.(*gatewaySession); ok {
		instance = gateway.instance
	}
	return NodePresence{
		GatewayInstance: instance,
		NodeID:          nodeID,
		ConnectionID:    entry.connectionID,
		Online:          true,
		ConnectedAt:     entry.connectedAt,
	}
}

func (r *Registry) Close() error {
	r.mu.Lock()
	sessions := make([]RelaySession, 0, len(r.sessions))
	for nodeID, entry := range r.sessions {
		sessions = append(sessions, entry.session)
		delete(r.sessions, nodeID)
	}
	r.mu.Unlock()
	for _, session := range sessions {
		_ = session.Close()
	}
	return nil
}

var _ SessionRegistry = (*Registry)(nil)
