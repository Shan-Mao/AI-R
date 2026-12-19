package settings

import (
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	root := t.TempDir()
	s, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "system" || s.MCPPort != 8765 || s.MCPTransport != "streamable-http" {
		t.Fatalf("unexpected defaults: %+v", s)
	}
}

func TestSaveLoad(t *testing.T) {
	root := t.TempDir()
	s := Defaults()
	s.Theme = "dark"
	s.Accent = "#123456"
	s.MCPTransport = "streamable-http"
	s.MCPPort = 9001
	s.MCPToken = "tok"
	got, err := Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "dark" || got.MCPPort != 9001 {
		t.Fatalf("unexpected saved: %+v", got)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Theme != "dark" || loaded.Accent != "#123456" || loaded.MCPToken != "tok" || loaded.MCPTransport != "streamable-http" {
		t.Fatalf("unexpected loaded: %+v", loaded)
	}
}

func TestNormalizeInvalid(t *testing.T) {
	root := t.TempDir()
	s := Defaults()
	s.Theme = ""
	s.MCPTransport = "bogus"
	s.MCPPort = -5
	got, _ := Save(root, s)
	if got.Theme != "system" || got.MCPTransport != "streamable-http" || got.MCPPort != 8765 {
		t.Fatalf("normalize failed: %+v", got)
	}
}

func TestNewToken(t *testing.T) {
	a := NewToken()
	b := NewToken()
	if a == b || len(a) < 10 {
		t.Fatalf("bad tokens: %q %q", a, b)
	}
}
