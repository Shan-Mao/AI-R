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
	if s.Theme != "system" || s.ThemePreset != "classic-r" || s.MCPPort != 8765 || s.MCPTransport != "streamable-http" {
		t.Fatalf("unexpected defaults: %+v", s)
	}
}

func TestSaveLoad(t *testing.T) {
	root := t.TempDir()
	s := Defaults()
	s.Theme = "dark"
	s.ThemePreset = "custom"
	s.Accent = "#123456"
	s.CustomTheme = CustomTheme{
		Light: ThemeColors{Text: "#111111", Text2: "#222222", Bg: "#FFFFFF", Card: "#FAFAFA", Primary: "#336699", Aux: "#EEEEEE", Emphasis: "#FF6600"},
		Dark:  ThemeColors{Text: "#EEEEEE", Text2: "#BBBBBB", Bg: "#101010", Card: "#181818", Primary: "#6699CC", Aux: "#222222", Emphasis: "#FFAA00"},
	}
	s.MCPTransport = "streamable-http"
	s.MCPPort = 9001
	s.MCPToken = "tok"
	got, err := Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "dark" || got.ThemePreset != "custom" || got.MCPPort != 9001 {
		t.Fatalf("unexpected saved: %+v", got)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Theme != "dark" || loaded.Accent != "#123456" || loaded.MCPToken != "tok" || loaded.MCPTransport != "streamable-http" {
		t.Fatalf("unexpected loaded: %+v", loaded)
	}
	if loaded.ThemePreset != "custom" || loaded.CustomTheme.Dark.Primary != "#6699CC" || loaded.CustomTheme.Light.Bg != "#FFFFFF" {
		t.Fatalf("custom theme not persisted: %+v", loaded.CustomTheme)
	}
}

func TestNormalizeInvalid(t *testing.T) {
	root := t.TempDir()
	s := Defaults()
	s.Theme = ""
	s.ThemePreset = "bogus"
	s.MCPTransport = "bogus"
	s.MCPPort = -5
	got, _ := Save(root, s)
	if got.Theme != "system" || got.ThemePreset != "classic-r" || got.MCPTransport != "streamable-http" || got.MCPPort != 8765 {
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
