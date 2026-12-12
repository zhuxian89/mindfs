package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"mindfs-cloud/internal/connector"
	"mindfs-cloud/internal/store"
)

func TestGatewayRestartTargetsOwnedProcess(t *testing.T) {
	a := newBrowserTestApp(t)
	token := browserUserSession(t, a)
	node := store.Node{ID: "restart-node", DeviceID: "dev", OwnerUserID: browserUserID(t, a, token), Name: "Gateway", Status: "active", AccessMode: "node_auth", CreatedAt: time.Now()}
	createRelayTestNode(t, a, node, []byte("restart-code"))
	post := func(origin, session, instance string, want int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/nodes/"+node.ID+"/restart-gateway", strings.NewReader(`{"gateway_instance":"`+instance+`"}`))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: userSessionCookie, Value: session})
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("got %d %s, want %d", w.Code, w.Body.String(), want)
		}
	}
	const origin = "https://relay.example.com"
	post(origin, "", "abc", 401)
	post("https://elsewhere.example", token, "abc", 403)
	post(origin, token, "abc", 409)
	legacy := &trackingRelaySession{}
	a.registry.Register(node.ID, "legacy", legacy)
	post(origin, token, "abc", 409)
	if legacy.closed {
		t.Fatal("legacy node disconnected")
	}
	handler := connector.NewHandler(nil, a.registry)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeAuthenticated(w, r, node) }))
	defer server.Close()
	headers := http.Header{}
	headers.Set("X-Local-AI-Gateway-Instance", "abc")
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), headers)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	deadline := time.Now().Add(3 * time.Second)
	for a.relayNodePayload(node).GatewayInstance != "abc" {
		if time.Now().After(deadline) {
			t.Fatal("gateway not registered")
		}
		time.Sleep(time.Millisecond)
	}
	other := registerTestSession(t, a, "other@qq.com", "another-password")
	post(origin, other, "abc", 404)
	post(origin, token, "stale", 409)
	post(origin, token, "abc", 202)
	ws.SetReadDeadline(deadline)
	// yamux can send a ping before the restart control frame.
	for err == nil {
		_, _, err = ws.ReadMessage()
	}
	closeErr, ok := err.(*websocket.CloseError)
	if !ok || closeErr.Code != 4101 || closeErr.Text != "restart-gateway:abc" {
		t.Fatalf("unexpected command %v", err)
	}
}
