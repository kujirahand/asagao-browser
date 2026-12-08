package netload

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/download"
)

func TestLoadDownloadsZip(t *testing.T) {
	payload := []byte("PK\x03\x04 dummy archive bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	ld := &Loader{DownloadDir: dir, AllowDownloads: true}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/files/sample.zip"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Downloaded == nil {
		t.Fatal("Downloaded is nil")
	}
	if doc.Downloaded.Filename != "sample.zip" || doc.Downloaded.Size != int64(len(payload)) {
		t.Errorf("Downloaded = %+v", doc.Downloaded)
	}
	if doc.Downloaded.Path != filepath.Join(dir, "sample.zip") {
		t.Errorf("Path = %q", doc.Downloaded.Path)
	}
	got, err := os.ReadFile(doc.Downloaded.Path)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("saved content = %q, %v", got, err)
	}
	page, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "sample.zip") {
		t.Errorf("notice page lacks file name: %s", page)
	}
	doc.Cleanup()
	if _, err := os.Stat(doc.Path); err == nil {
		t.Error("notice page not cleaned up")
	}
	if _, err := os.Stat(doc.Downloaded.Path); err != nil {
		t.Errorf("downloaded file removed by Cleanup: %v", err)
	}
}

func TestLoadDownloadsAttachmentHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Disposition", `attachment; filename="saved.html"`)
		w.Write([]byte("<p>dummy</p>"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	doc, err := (&Loader{DownloadDir: dir, AllowDownloads: true}).Load(context.Background(), Request{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if doc.Downloaded == nil || doc.Downloaded.Filename != "saved.html" {
		t.Fatalf("Downloaded = %+v", doc.Downloaded)
	}
}

func TestLoadHTMLIsNotDownloaded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<html><body><p>hello</p></body></html>"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	doc, err := (&Loader{DownloadDir: dir, AllowDownloads: true}).Load(context.Background(), Request{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if doc.Downloaded != nil {
		t.Errorf("Downloaded = %+v, want nil", doc.Downloaded)
	}
	if filepath.Base(doc.Path) != "index.html" {
		t.Errorf("Path = %q", doc.Path)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("download dir not empty: %v", entries)
	}
}

func TestLoadForceDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<p>dummy</p>"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	doc, err := (&Loader{DownloadDir: dir, AllowDownloads: true}).Load(context.Background(), Request{URL: srv.URL + "/page", ForceDownload: true, DownloadFilename: "mine.html"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if doc.Downloaded == nil || doc.Downloaded.Filename != "mine.html" {
		t.Fatalf("Downloaded = %+v", doc.Downloaded)
	}
}

func TestLoadErrorStatusIsNotDownloaded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("dummy"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	doc, err := (&Loader{DownloadDir: dir, AllowDownloads: true}).Load(context.Background(), Request{URL: srv.URL, ForceDownload: true})
	if doc != nil {
		defer doc.Cleanup()
		if doc.Downloaded != nil {
			t.Error("error status was downloaded")
		}
	}
	_ = err
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("download dir not empty: %v", entries)
	}
}

func TestLoadDownloadDisabledByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		w.Write([]byte("PK\x03\x04 dummy archive bytes"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	doc, _ := (&Loader{DownloadDir: dir}).Load(context.Background(), Request{URL: srv.URL + "/files/sample.zip"})
	if doc != nil {
		defer doc.Cleanup()
		if doc.Downloaded != nil {
			t.Errorf("Downloaded = %+v, want nil", doc.Downloaded)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("download dir not empty: %v", entries)
	}
}

func TestLoadDownloadRejectsOversizeContentLength(t *testing.T) {
	read := false
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		h.Set("Content-Type", "application/zip")
		return &http.Response{
			Status:        "200 OK",
			StatusCode:    http.StatusOK,
			Header:        h,
			Body:          trackingBody{read: &read},
			Request:       r,
			ContentLength: download.MaxBytes + 1,
		}, nil
	})}
	dir := t.TempDir()
	ld := &Loader{Client: client, DownloadDir: dir, AllowDownloads: true}
	doc, err := ld.Load(context.Background(), Request{URL: "http://example.com/huge.zip"})
	if doc != nil {
		defer doc.Cleanup()
	}
	if err == nil {
		t.Fatal("Load succeeded, want error for oversize download")
	}
	if read {
		t.Error("body was read for a download rejected by Content-Length")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("download dir not empty: %v", entries)
	}
}
