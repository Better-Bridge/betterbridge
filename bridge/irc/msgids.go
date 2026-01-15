package birc

import (
	"strings"
	"sync"

	lru "github.com/hashicorp/golang-lru/v2"
)

const (
	// localIDPrefix starts every ID the bridge makes up for the gateway (see newMsgID).
	localIDPrefix = "mbirc-"
	// localIDExtra marks the first line of a sent message with its local ID.
	localIDExtra   = "irc-local-id"
	tagMsgID       = "msgid"
	msgIDCacheSize = 5000
	maxPendingEcho = 50
)

type pendingEcho struct {
	text    string
	localID string
}

// msgIDs links the IDs the bridge gives the gateway for sent messages to the msgids
// the server assigns them, which only arrive with echo-message.
type msgIDs struct {
	mu            sync.Mutex
	pending       map[string][]pendingEcho
	localToServer *lru.Cache[string, string]
	serverToLocal *lru.Cache[string, string]
	seen          *lru.Cache[string, struct{}]
}

func newMsgIDs() *msgIDs {
	localToServer, _ := lru.New[string, string](msgIDCacheSize)
	serverToLocal, _ := lru.New[string, string](msgIDCacheSize)
	seen, _ := lru.New[string, struct{}](msgIDCacheSize)

	return &msgIDs{
		pending:       make(map[string][]pendingEcho),
		localToServer: localToServer,
		serverToLocal: serverToLocal,
		seen:          seen,
	}
}

// sent records a line sent to channel, so that its echo can be matched.
func (m *msgIDs) sent(channel, text, localID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := strings.ToLower(channel)
	m.pending[key] = append(m.pending[key], pendingEcho{text: text, localID: localID})

	if queue := m.pending[key]; len(queue) > maxPendingEcho {
		m.pending[key] = queue[len(queue)-maxPendingEcho:]
	}
}

// echoed matches an echoed line to the oldest sent line with the same text, or that
// starts with it when the line was split, and drops the lines sent before it, whose
// echoes never came.
func (m *msgIDs) echoed(channel, text, serverID string) {
	if serverID != "" {
		m.seen.Add(serverID, struct{}{})
	}

	if text == "" {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	key := strings.ToLower(channel)
	queue := m.pending[key]

	for i, p := range queue {
		if p.text != text && !strings.HasPrefix(p.text, text) {
			continue
		}

		m.pending[key] = queue[i+1:]

		if p.localID != "" && serverID != "" {
			m.localToServer.Add(p.localID, serverID)
			m.serverToLocal.Add(serverID, p.localID)
		}

		return
	}
}

// received records the msgid of a message from the server.
func (m *msgIDs) received(serverID string) {
	if serverID != "" {
		m.seen.Add(serverID, struct{}{})
	}
}

// toServer returns the server msgid for an ID the gateway uses for an IRC message,
// and false when there is none, such as a message whose echo never came.
func (m *msgIDs) toServer(id string) (string, bool) {
	if strings.HasPrefix(id, localIDPrefix) {
		return m.localToServer.Get(id)
	}

	if m.seen.Contains(id) {
		return id, true
	}

	return "", false
}

// toGateway returns the ID the gateway knows a server msgid by.
func (m *msgIDs) toGateway(serverID string) string {
	if localID, ok := m.serverToLocal.Get(serverID); ok {
		return localID
	}

	return serverID
}
