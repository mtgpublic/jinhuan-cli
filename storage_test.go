package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestStorageRecords(t *testing.T) {
	root := testLocalDir(t)
	key, e := localCipher(root)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(root, proxyFile)
	raw := []byte("http://127.0.0.1:7890")
	legacy, e := newGCM(key[:])
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(root, 0755); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, legacy.Seal(nil, nil, raw, []byte(proxyFile)), 0600); e != nil {
		t.Fatal(e)
	}
	if readProxy() != string(raw) {
		t.Fatal("legacy proxy")
	}
	var prev []byte
	for range 2 {
		if e = persistProxy(string(raw)); e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(path)
		if e != nil || !bytes.HasPrefix(b, []byte(recordPrefix)) || bytes.Contains(b, raw) || readProxy() != string(raw) {
			t.Fatal("updated record", e)
		}
		if prev != nil && bytes.Equal(prev[:len(recordPrefix)+saltSize], b[:len(recordPrefix)+saltSize]) {
			t.Fatal("reused salt")
		}
		prev = b
		if _, e = openFileData(key, path+"-other", b); e == nil {
			t.Fatal("accepted swapped record")
		}
		for _, index := range []int{0, len(recordPrefix), len(b) - 1} {
			corrupt := bytes.Clone(b)
			corrupt[index] ^= 1
			if _, e = openFileData(key, path, corrupt); e == nil {
				t.Fatal("accepted changed record")
			}
		}
		if _, e = openFileData(key, path, b[:len(recordPrefix)]); e == nil {
			t.Fatal("accepted short record")
		}
	}
	if _, e = readRecord(path, 4); e == nil {
		t.Fatal("ignored file size")
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{root, path} {
			st, e := os.Stat(p)
			if e != nil || st.Mode().Perm()&0077 != 0 {
				t.Fatal("permissions", p, e)
			}
		}
	}
}
func TestStorageRejectsLinks(t *testing.T) {
	dir := testLocalDir(t)
	outside := t.TempDir()
	if e := os.Symlink(outside, dir); e != nil {
		t.Skip(e)
	}
	if persistProxy(directMode) == nil || readProxy() != blockedMode || markAnnounced() == nil || setAuto(true) == nil {
		t.Fatal("followed linked directory")
	}
	if entries, e := os.ReadDir(outside); e != nil || len(entries) != 0 {
		t.Fatal(entries, e)
	}
	if e := os.Remove(dir); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(filepath.Join(outside, "missing"), filepath.Join(dir, proxyFile)); e != nil {
		t.Fatal(e)
	}
	if readProxy() != blockedMode {
		t.Fatal("linked proxy")
	}
}
func TestLostKeyWithCacheOnly(t *testing.T) {
	dir := testLocalDir(t)
	key, e := localCipher(dir)
	if e != nil {
		t.Fatal(e)
	}
	d := &stickerDisk{dir: filepath.Join(dir, stickerFolder), aead: key}
	d.write("test", "media", []byte("test"))
	if e = keyring.Delete(keyService, keyAccount); e != nil {
		t.Fatal(e)
	}
	if _, e = localCipher(dir); e == nil {
		t.Fatal("replaced missing key")
	}
}
