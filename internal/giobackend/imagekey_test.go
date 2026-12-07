package giobackend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBuilderImageKeyFileStamp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(path, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, t1, t1); err != nil {
		t.Fatal(err)
	}

	b := &builder{rootDir: dir}
	key1 := b.imageKey("pic.png", dir)
	if key1 == dir+"\x00pic.png" {
		t.Fatalf("key1 = %q, want file stamp appended", key1)
	}
	if key1Again := b.imageKey("pic.png", dir); key1Again != key1 {
		t.Fatalf("unchanged file key changed: %q -> %q", key1, key1Again)
	}

	// ファイルを書き換えて更新時刻を変えると、キャッシュキーが変わること。
	if err := os.WriteFile(path, []byte("v2-updated"), 0o644); err != nil {
		t.Fatal(err)
	}
	t2 := t1.Add(2 * time.Second)
	if err := os.Chtimes(path, t2, t2); err != nil {
		t.Fatal(err)
	}
	key2 := b.imageKey("pic.png", dir)
	if key2 == key1 {
		t.Fatalf("key did not change after file update: %q", key2)
	}

	// 絶対パス指定でもスタンプが付くこと。
	absKey := b.imageKey(path, "")
	if absKey == "\x00"+path {
		t.Fatalf("absKey = %q, want file stamp appended", absKey)
	}

	// 存在しないファイルは Stat 失敗時にスタンプなしの従来キーへフォールバックすること。
	missingKey := b.imageKey("missing.png", dir)
	wantMissing := dir + "\x00missing.png"
	if missingKey != wantMissing {
		t.Fatalf("missing file key = %q, want %q", missingKey, wantMissing)
	}
	// 後からファイルが作られるとスタンプが付いてキーが変わること。
	missingPath := filepath.Join(dir, "missing.png")
	if err := os.WriteFile(missingPath, []byte("now-present"), 0o644); err != nil {
		t.Fatal(err)
	}
	if recoveredKey := b.imageKey("missing.png", dir); recoveredKey == missingKey {
		t.Fatalf("key did not change after missing file was created: %q", recoveredKey)
	}
}

func TestBuilderImageKeyDataURI(t *testing.T) {
	dir := t.TempDir()
	b := &builder{rootDir: dir}
	const uri = "data:image/png;base64,iVBORw0KGgo="
	if got := b.imageKey(uri, dir); got != uri {
		t.Fatalf("data URI key = %q, want %q (no stamp)", got, uri)
	}
	const upper = "DATA:image/png;base64,iVBORw0KGgo="
	if got := b.imageKey(upper, dir); got != upper {
		t.Fatalf("uppercase data URI key = %q, want %q (no stamp)", got, upper)
	}
}
