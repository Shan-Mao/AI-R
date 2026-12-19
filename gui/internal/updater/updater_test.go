package updater

import "strings"
import "testing"

func TestCheckUnconfigured(t *testing.T) {
	st := Check("", "")
	if st.Configured || !strings.Contains(st.Message, "未配置") {
		t.Fatalf("unexpected: %+v", st)
	}
	if st.CurrentVersion == "" {
		t.Fatal("version empty")
	}
}

func TestCheckConfigured(t *testing.T) {
	st := Check("me", "AI-R")
	if !st.Configured || !strings.Contains(st.Message, "me/AI-R") {
		t.Fatalf("unexpected: %+v", st)
	}
}
