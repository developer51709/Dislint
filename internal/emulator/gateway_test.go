package emulator

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/dislint/dislint/internal/world"
)

func testEmulator(t *testing.T) *Emulator {
	t.Helper()
	w := world.Build(&world.Fixture{
		Bot: &world.BotSpec{ID: "100000000000000001", Username: "DislintBot"},
		Guilds: []world.GuildSpec{{
			ID:   "900000000000000001",
			Name: "Test Guild",
			Channels: []world.Channel{
				{ID: "200000000000000001", Type: 0, Name: "general"},
			},
		}},
	})
	emu := New(w, Options{Port: 0, Clock: "virtual"})
	if err := emu.Start(); err != nil {
		t.Fatalf("start emulator: %v", err)
	}
	t.Cleanup(func() { _ = emu.Close() })
	return emu
}

func readPayload(t *testing.T, ctx context.Context, conn *websocket.Conn) map[string]any {
	t.Helper()
	readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, data, err := conn.Read(readCtx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decode %q: %v", data, err)
	}
	return payload
}

func TestGatewayIdentifySendsReady(t *testing.T) {
	emu := testEmulator(t)
	ctx := context.Background()

	conn, _, err := websocket.Dial(ctx, emu.GatewayURL()+"?v=10&encoding=json", nil)
	if err != nil {
		t.Fatalf("dial gateway: %v", err)
	}
	defer conn.CloseNow()

	hello := readPayload(t, ctx, conn)
	if hello["op"].(float64) != 10 {
		t.Fatalf("expected HELLO op 10, got %v", hello)
	}

	identify := map[string]any{
		"op": 2,
		"d": map[string]any{
			"token":   emu.World().Token,
			"intents": 33281,
			"properties": map[string]any{
				"os": "linux", "browser": "dislint", "device": "dislint",
			},
		},
	}
	data, _ := json.Marshal(identify)
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatalf("write identify: %v", err)
	}

	ready := readPayload(t, ctx, conn)
	if ready["t"] != "READY" {
		t.Fatalf("expected READY, got %v", ready)
	}
	body := ready["d"].(map[string]any)
	if body["session_id"] == "" {
		t.Fatalf("READY had no session_id: %v", body)
	}
	guilds, _ := body["guilds"].([]any)
	if len(guilds) != 1 {
		t.Fatalf("expected 1 guild in READY, got %v", body["guilds"])
	}

	select {
	case <-emu.Ready():
	case <-time.After(time.Second):
		t.Fatal("emulator did not report readiness after IDENTIFY")
	}
}

func TestGatewayRejectsBadTokenWith4004(t *testing.T) {
	emu := testEmulator(t)
	ctx := context.Background()

	conn, _, err := websocket.Dial(ctx, emu.GatewayURL()+"?v=10&encoding=json", nil)
	if err != nil {
		t.Fatalf("dial gateway: %v", err)
	}
	defer conn.CloseNow()

	_ = readPayload(t, ctx, conn) // HELLO

	data, _ := json.Marshal(map[string]any{"op": 2, "d": map[string]any{"token": "wrong"}})
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatalf("write identify: %v", err)
	}

	readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, _, err = conn.Read(readCtx)
	if err == nil {
		t.Fatal("expected the connection to close")
	}
	if status := websocket.CloseStatus(err); status != websocket.StatusCode(4004) {
		t.Fatalf("expected close 4004, got %v (%v)", status, err)
	}
}

func TestRESTGatewayBotUsesRequestHost(t *testing.T) {
	emu := testEmulator(t)

	req, _ := http.NewRequest(http.MethodGet, emu.BaseURL()+"/api/v10/gateway/bot", nil)
	req.Header.Set("Authorization", "Bot "+emu.World().Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}

	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.URL != emu.GatewayURL() {
		t.Fatalf("expected gateway url %q, got %q", emu.GatewayURL(), body.URL)
	}
}
