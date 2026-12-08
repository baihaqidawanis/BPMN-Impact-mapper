package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/api"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/repoupload"
)

func repoZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("shop-main/backend/main.go")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte("package main\n"))
	if err := w.SetComment("0123456789abcdef0123456789abcdef01234567"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadRequest(t *testing.T, field, name string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile(field, name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/repositories", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestRepositoryUploadAndListing(t *testing.T) {
	h := api.Handler{Uploads: &repoupload.Store{Root: t.TempDir()}, RepositoryPolicy: api.RepositoryPolicy{LocalPathsDisabled: true}}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, uploadRequest(t, "archive", "shop-main.zip", repoZip(t)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body)
	}
	var up repoupload.Upload
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
		t.Fatal(err)
	}
	if up.Path == "" || up.Revision != "0123456789abcdef0123456789abcdef01234567" || up.Files != 1 {
		t.Fatalf("unexpected upload: %+v", up)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/repositories", nil))
	var listing struct {
		UploadsEnabled    bool                `json:"uploads_enabled"`
		LocalPathsAllowed bool                `json:"local_paths_allowed"`
		Uploads           []repoupload.Upload `json:"uploads"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	if !listing.UploadsEnabled || listing.LocalPathsAllowed || len(listing.Uploads) != 1 || listing.Uploads[0].ID != up.ID {
		t.Fatalf("unexpected listing: %+v", listing)
	}

	for name, req := range map[string]*http.Request{
		"wrong field": uploadRequest(t, "file", "shop.zip", repoZip(t)),
		"not zip ext": uploadRequest(t, "archive", "shop.tar", repoZip(t)),
		"bad archive": uploadRequest(t, "archive", "shop.zip", []byte("nope")),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d %s", name, rec.Code, rec.Body)
		}
	}
}

func singleFileZip(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write([]byte(body))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// workspaceRequest sends each archive after a "folder" field (skipped when
// the folder is "-").
func workspaceRequest(t *testing.T, parts ...[3]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, p := range parts {
		if p[0] != "-" {
			if err := mw.WriteField("folder", p[0]); err != nil {
				t.Fatal(err)
			}
		}
		part, err := mw.CreateFormFile("archive", p[1])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte(p[2]))
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/repositories", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestRepositoryUploadOfSeparateRepositories(t *testing.T) {
	h := api.Handler{Uploads: &repoupload.Store{Root: t.TempDir()}}
	frontend := string(singleFileZip(t, "shop-fe-main/app.tsx", "export const app = 1"))
	backend := string(singleFileZip(t, "shop-be-main/main.go", "package main"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, workspaceRequest(t, [3]string{"frontend", "shop-fe-main.zip", frontend}, [3]string{"backend", "shop-be-main.zip", backend}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("workspace upload status %d: %s", rec.Code, rec.Body)
	}
	var up repoupload.Upload
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
		t.Fatal(err)
	}
	if up.Files != 2 || len(up.Parts) != 2 || up.Parts[0].Folder != "backend" || up.Parts[1].Folder != "frontend" {
		t.Fatalf("unexpected workspace: %+v", up)
	}
	for _, file := range []string{"frontend/app.tsx", "backend/main.go"} {
		if _, err := os.Stat(filepath.Join(up.Path, filepath.FromSlash(file))); err != nil {
			t.Fatalf("%s missing from the workspace: %v", file, err)
		}
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, workspaceRequest(t, [3]string{"-", "a.zip", frontend}, [3]string{"-", "b.zip", backend}))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_ARCHIVE") {
		t.Fatalf("several archives without folders must be rejected, got %d %s", rec.Code, rec.Body)
	}
}

func TestRepositoryUploadsDisabled(t *testing.T) {
	rec := httptest.NewRecorder()
	api.Handler{}.ServeHTTP(rec, uploadRequest(t, "archive", "shop.zip", repoZip(t)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when uploads are disabled, got %d", rec.Code)
	}
}
