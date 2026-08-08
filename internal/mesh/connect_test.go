package mesh

import "testing"

func TestConnectOffline(t *testing.T) {
	c := Connect("127.0.0.1:1", "127.0.0.1:2")
	if c.Client != nil {
		t.Fatal("expected nil client when both endpoints refuse")
	}
	if c.Label != "OFFLINE" {
		t.Fatalf("label=%q want OFFLINE", c.Label)
	}
}

func TestConnectPrimaryEmptyDefaultsLocalhost(t *testing.T) {
	// empty primary → localhost:6379; without local Redis should fall through / offline
	c := Connect("", "127.0.0.1:2")
	if c.Label == "" {
		t.Fatal("empty label")
	}
	if c.Client != nil {
		_ = c.Client.Close()
	}
}
