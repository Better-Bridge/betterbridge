package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newWebsocketTestAPI(t *testing.T) (chan config.Message, *websocket.Conn) {
	t.Helper()

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = "api.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[api.test]\nBindAddress=\"127.0.0.1:0\"\n"))

	remote := make(chan config.Message, 1)

	b, isAPI := New(&bridge.Config{Bridge: &br, Remote: remote}).(*API)
	require.True(t, isAPI)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = b.mrouter.HandleRequest(w, r)
	}))
	t.Cleanup(srv.Close)

	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	require.NoError(t, err)

	_ = resp.Body.Close()

	t.Cleanup(func() { _ = conn.Close() })

	return remote, conn
}

func TestWebsocketClientIsGreeted(t *testing.T) {
	_, conn := newWebsocketTestAPI(t)

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))

	var greeting config.Message

	require.NoError(t, conn.ReadJSON(&greeting))
	assert.Equal(t, config.EventAPIConnected, greeting.Event)
}

func TestWebsocketMessageReachesGateway(t *testing.T) {
	remote, conn := newWebsocketTestAPI(t)

	data, err := json.Marshal(config.Message{Text: "hello", Username: "alice"})
	require.NoError(t, err)
	require.NoError(t, conn.WriteMessage(websocket.TextMessage, data))

	select {
	case msg := <-remote:
		assert.Equal(t, "hello", msg.Text)
		assert.Equal(t, "alice", msg.Username)
		assert.Equal(t, protocolName, msg.Protocol)
		assert.Equal(t, "api.test", msg.Account)
	case <-time.After(5 * time.Second):
		t.Fatal("message from the websocket client never reached the gateway")
	}
}
