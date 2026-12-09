package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bots/botsmith/internal/llm"
)

func TestListIn(t *testing.T) {
	dir := t.TempDir()

	tr1, err := OpenIn(dir, "sess1")
	if err != nil {
		t.Fatalf("open sess1: %v", err)
	}
	if err := tr1.Append(llm.ChatMessage{Role: llm.RoleUser, Content: "fix the login bug please"}); err != nil {
		t.Fatalf("append: %v", err)
	}
	tr1.Close()

	// Back-date sess1 so sess2 (created after) sorts first.
	oldTime := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "sess1.jsonl"), oldTime, oldTime); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	tr2, err := OpenIn(dir, "sess2")
	if err != nil {
		t.Fatalf("open sess2: %v", err)
	}
	if err := tr2.Append(llm.ChatMessage{Role: llm.RoleUser, Content: "now add tests"}); err != nil {
		t.Fatalf("append: %v", err)
	}
	tr2.Close()

	infos, err := ListIn(dir)
	if err != nil {
		t.Fatalf("ListIn: %v", err)
	}
	if len(infos) != 2 {
		t.Fatalf("got %d sessions, want 2", len(infos))
	}
	if infos[0].ID != "sess2" || infos[1].ID != "sess1" {
		t.Fatalf("got order %s, %s; want sess2 then sess1 (newest first)", infos[0].ID, infos[1].ID)
	}
	if infos[1].Preview != "fix the login bug please" {
		t.Fatalf("got preview %q, want the first user message", infos[1].Preview)
	}
	if infos[1].NumLines != 1 {
		t.Fatalf("got NumLines %d, want 1", infos[1].NumLines)
	}
}

func TestListInMissingDir(t *testing.T) {
	infos, err := ListIn(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("ListIn on a missing dir should not error, got: %v", err)
	}
	if infos != nil {
		t.Fatalf("got %v, want nil for a missing dir", infos)
	}
}

func TestFirstUserPreviewTruncates(t *testing.T) {
	long := ""
	for i := 0; i < 20; i++ {
		long += "word "
	}
	got := firstUserPreview([]llm.ChatMessage{{Role: llm.RoleUser, Content: long}})
	if len([]rune(got)) > previewMaxLen {
		t.Fatalf("preview length %d exceeds previewMaxLen %d: %q", len([]rune(got)), previewMaxLen, got)
	}
}
