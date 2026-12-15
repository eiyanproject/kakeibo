package handlers

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func uploadsIn(t *testing.T, dir string) map[string]bool {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, uploadPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, m := range matches {
		out[m] = true
	}
	return out
}

// An upload that fails to parse is never previewed or committed, so nothing
// else would remove it: the statement must not be left in the temp dir.
func TestImportPreviewRemovesUnparseableUpload(t *testing.T) {
	before := uploadsIn(t, os.TempDir())

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("account_id", "1")
	fw, err := mw.CreateFormFile("file", "statement.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("Date,Merchant\n\"unterminated\n"))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/import/preview", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	(&Handlers{}).ImportPreview(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("preview of a broken CSV: got %d, want 400", rec.Code)
	}

	for f := range uploadsIn(t, os.TempDir()) {
		if !before[f] {
			t.Errorf("unparseable upload left behind: %s", f)
			_ = os.Remove(f)
		}
	}
}

// A previewed upload that is never committed is swept once it is older than
// the limit; a fresh one (a preview still on screen) and other files stay.
func TestSweepStaleUploads(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	stale := write(uploadPrefix+"old", 2*time.Hour)
	fresh := write(uploadPrefix+"new", 5*time.Minute)
	other := write("someone-else", 48*time.Hour)

	removed, err := SweepStaleUploads(dir, time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Errorf("removed %d, want 1", removed)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale upload still there (err %v)", err)
	}
	for _, p := range []string{fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", filepath.Base(p), err)
		}
	}
}
