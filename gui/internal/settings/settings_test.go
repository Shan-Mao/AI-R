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
	if s.CRANMirror != DefaultCRANMirror || s.PkgSearchSource != DefaultPkgSearchSource {
		t.Fatalf("unexpected rpkg defaults: mirror=%q search=%q", s.CRANMirror, s.PkgSearchSource)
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
	s.CRANMirror = "https://mirrors.ustc.edu.cn/CRAN/"
	s.PkgSearchSource = "cran-cn"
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
	if loaded.CRANMirror != "https://mirrors.ustc.edu.cn/CRAN/" || loaded.PkgSearchSource != "cran-cn" {
		t.Fatalf("rpkg settings not persisted: %+v", loaded)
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
	s.CRANMirror = "   "
	s.PkgSearchSource = "bogus"
	got, _ := Save(root, s)
	if got.Theme != "system" || got.ThemePreset != "classic-r" || got.MCPTransport != "streamable-http" || got.MCPPort != 8765 {
		t.Fatalf("normalize failed: %+v", got)
	}
	if got.CRANMirror != DefaultCRANMirror || got.PkgSearchSource != DefaultPkgSearchSource {
		t.Fatalf("rpkg normalize failed: mirror=%q search=%q", got.CRANMirror, got.PkgSearchSource)
	}
}

func TestNormalizeLegacyPreset(t *testing.T) {
	root := t.TempDir()
	s := Defaults()
	s.ThemePreset = "research-teal"
	got, err := Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	if got.ThemePreset != "amber-gold" {
		t.Fatalf("legacy preset not migrated: %+v", got)
	}
}

func TestGradientMosaicPreset(t *testing.T) {
	if !ValidThemePreset("gradient-mosaic") {
		t.Fatal("expected gradient-mosaic to be a valid theme preset")
	}
	root := t.TempDir()
	s := Defaults()
	s.ThemePreset = "gradient-mosaic"
	got, err := Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	if got.ThemePreset != "gradient-mosaic" {
		t.Fatalf("expected gradient-mosaic after save, got: %q", got.ThemePreset)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ThemePreset != "gradient-mosaic" {
		t.Fatalf("expected gradient-mosaic after load, got: %q", loaded.ThemePreset)
	}
}

func TestNewToken(t *testing.T) {
	a := NewToken()
	b := NewToken()
	if a == b || len(a) < 10 {
		t.Fatalf("bad tokens: %q %q", a, b)
	}
}
