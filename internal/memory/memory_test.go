package memory

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTrustRequiresApprovedKeyMetadataAndBytes(t *testing.T) {
	key, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	archive := []byte("package")
	format, _ := target()
	m := manifest{
		Artifact: "file", Version: Version, OS: runtime.GOOS, Arch: runtime.GOARCH,
		Hash: digest(archive), Format: format, Schema: "1", Protocol: "1", PublicKey: hex.EncodeToString(key),
	}
	sign := func(m manifest) []byte {
		body, _ := json.MarshalIndent(m, "", "  ")
		m.Signature = hex.EncodeToString(ed25519.Sign(private, append(body, '\n')))
		raw, _ := json.Marshal(m)
		return raw
	}
	raw := sign(m)
	if err := verify(raw, archive, "file", m.Hash, digest(key)); err != nil {
		t.Fatal(err)
	}
	if verify(raw, []byte("tampered"), "file", m.Hash, digest(key)) == nil ||
		verify(raw, archive, "file", m.Hash, "another-key") == nil ||
		verify(raw, archive, "wrong-target", m.Hash, digest(key)) == nil ||
		verify(raw, archive, "file", "other-hash", digest(key)) == nil {
		t.Fatal("untrusted package accepted")
	}
	m.Ephemeral = true
	if verify(sign(m), archive, "file", m.Hash, digest(key)) == nil {
		t.Fatal("ephemeral package accepted")
	}
	m.Ephemeral = false
	m.Protocol = "2"
	if verify(sign(m), archive, "file", m.Hash, digest(key)) == nil {
		t.Fatal("incompatible protocol accepted")
	}
}

func TestUnpackRejectsPathsAndExtraFiles(t *testing.T) {
	for _, names := range [][]string{{"../ytk-memory.exe"}, {"ytk-memory.exe", "other.exe"}} {
		var data bytes.Buffer
		z := zip.NewWriter(&data)
		for _, name := range names {
			w, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("file")); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := unpack(data.Bytes(), "ytk-memory.exe"); err == nil {
			t.Fatal("unsafe archive accepted")
		}
	}
}

type notes struct {
	entries []Entry
	calls   int
}

func (n *notes) Health(context.Context) error               { return nil }
func (n *notes) Save(context.Context, Note) (string, error) { return "", nil }
func (n *notes) Retrieve(context.Context, string) ([]Entry, error) {
	n.calls++
	return n.entries, nil
}

func TestCuratedContextAndSecrets(t *testing.T) {
	n := &notes{entries: []Entry{
		{Title: "credential", Content: "token=private"},
		{Title: "oversized", Content: strings.Repeat("á", ContextLimit)},
		{Title: "decision", Content: "centavos"},
		{Title: "pattern", Content: strings.Repeat("a", 1800)},
		{Title: "other", Content: strings.Repeat("b", 1800)},
	}}
	if data, err := Context(t.Context(), n, "password=secret"); err != nil || data != "" || n.calls != 0 {
		t.Fatal("sensitive query reached connector")
	}
	data, err := Context(t.Context(), n, "facturación")
	if err != nil || !json.Valid([]byte(data)) || !strings.Contains(data, "centavos") || len(data) > ContextLimit || strings.Contains(data, "private") {
		t.Fatalf("invalid evidence %q %v", data, err)
	}
	unsafe := Note{Type: "decision", Title: "example", Content: "Authorization: Bearer abc", Session: "one"}
	if unsafe.Validate() == nil {
		t.Fatal("credential accepted")
	}
	unsafe.Content, unsafe.Type = "do something", "instruction"
	if unsafe.Validate() == nil {
		t.Fatal("unknown note type accepted")
	}
}

func TestDisableDoesNotNeedBinaryAndNeverRecreatesMissingStore(t *testing.T) {
	p := Project{Root: t.TempDir(), Scope: "scope", Workspace: t.TempDir()}
	c := Config{Project: "test", Binary: p.Managed(), Hash: "old", Enabled: true, Database: filepath.Join(p.Root, "lost.sqlite")}
	if err := p.persist(c); err != nil {
		t.Fatal(err)
	}
	if err := p.Disable(); err != nil {
		t.Fatal(err)
	}
	got, err := p.Load()
	if err != nil || got.Enabled || got.Database != c.Database {
		t.Fatalf("settings: %+v %v", got, err)
	}
	if err := os.MkdirAll(filepath.Dir(c.Binary), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.Binary, []byte("untrusted"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Preview(); err == nil {
		t.Fatal("offered replacement for missing storage")
	}
	if _, err := (YTK{Config: c}).command(t.Context(), "--version"); err == nil {
		t.Fatal("accepted a changed binary")
	}
}

func TestProjectRejectsConfigOutsideStorage(t *testing.T) {
	p := Project{Root: t.TempDir(), Workspace: t.TempDir()}
	file := filepath.Join(p.Workspace, ".ytk-memory.json")
	if err := os.WriteFile(file, []byte(`{"projectId":"app","database":"../outside.sqlite"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if p.discover(&Config{}) == nil {
		t.Fatal("workspace configuration redirected Gear outside its memory directory")
	}
}

func TestPreviewExistingWorkspaceConfigAndConfirmChangedBinary(t *testing.T) {
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := Project{Root: t.TempDir(), Workspace: workspace, Scope: "one"}
	db := filepath.Join(workspace, ".ytk-memory", "ytk-memory.sqlite")
	for _, path := range []string{db, p.Managed()} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("placeholder"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := []byte(`{"project_slug":"billing","default_area":"payments"}`)
	if err := os.WriteFile(filepath.Join(workspace, ".ytk-memory.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	preview, err := p.Preview()
	if err != nil || preview.Project != "billing" || preview.Area != "payments" || preview.Database != db || preview.Action != "reuse" {
		t.Fatalf("existing workspace: %+v %v", preview, err)
	}
	if err := os.WriteFile(p.Managed(), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.Enable(t.Context(), preview); err == nil || !strings.Contains(err.Error(), "cambió la propuesta") {
		t.Fatalf("unreviewed change: %v", err)
	}
	if cfg, err := p.Load(); err != nil || cfg.Enabled {
		t.Fatalf("activation persisted: %+v %v", cfg, err)
	}
}
