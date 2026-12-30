package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/zalando/go-keyring"
)

const keyService = "jinhuan-cli"
const keyAccount = "local-data-v1"

const settingsLimit = 8 << 20
const recordPrefix = "JHENC2\x00"
const saltSize = 16

type storageKey [32]byte

func realDir(dir string) error {
	st, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !st.IsDir() {
		return errors.New("本机数据目录无效")
	}
	return nil
}
func privateDir(dir string) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	st, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !st.IsDir() {
		return errors.New("本机数据目录无效")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		f, e := os.Open(dir)
		if e != nil {
			return e
		}
		defer f.Close()
		opened, e := f.Stat()
		if e != nil || !os.SameFile(st, opened) {
			return errors.New("本机数据目录已变化")
		}
		return f.Chmod(0700)
	}
	return nil
}

func readRecord(path string, limit int64) ([]byte, error) {
	if e := realDir(filepath.Dir(path)); e != nil {
		return nil, e
	}
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errors.New("本机数据文件无效")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return nil, errors.New("本机数据文件已变化")
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > limit {
		return nil, errors.New("本机文件过大")
	}
	return b, nil
}

func localCipher(dir string) (*storageKey, error) {
	if e := realDir(dir); e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	encoded, e := keyring.Get(keyService, keyAccount)
	if errors.Is(e, keyring.ErrNotFound) {
		// Never silently replace a lost key for an existing encrypted account.
		for _, folder := range []string{dir, filepath.Join(dir, stickerFolder)} {
			if err := realDir(folder); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				return nil, err
			}
			files, err := os.ReadDir(folder)
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				if strings.HasSuffix(f.Name(), ".enc") {
					return nil, errors.New("本机数据密钥不可用")
				}
			}
		}
		key := make([]byte, 32)
		defer clear(key)
		if _, e = rand.Read(key); e != nil {
			return nil, e
		}
		encoded = base64.StdEncoding.EncodeToString(key)
		if e = keyring.Set(keyService, keyAccount, encoded); e != nil {
			return nil, e
		}
		encoded, e = keyring.Get(keyService, keyAccount)
	}
	if e != nil {
		return nil, e
	}
	key, e := base64.StdEncoding.DecodeString(encoded)
	defer clear(key)
	if e != nil || len(key) != 32 {
		return nil, errors.New("本机密钥不可用")
	}
	var root storageKey
	copy(root[:], key)
	return &root, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// A fresh salt isolates each write, even when rewriting the same file.
func recordCipher(root *storageKey, path string, salt []byte) (cipher.AEAD, error) {
	key, e := hkdf.Key(sha256.New, root[:], salt, recordPrefix+filepath.Base(path), 32)
	if e != nil {
		return nil, e
	}
	defer clear(key)
	return newGCM(key)
}
func sealFile(root *storageKey, path string, data []byte) ([]byte, error) {
	header := make([]byte, len(recordPrefix)+saltSize)
	copy(header, recordPrefix)
	salt := header[len(recordPrefix):]
	if _, e := rand.Read(salt); e != nil {
		return nil, e
	}
	a, e := recordCipher(root, path, salt)
	if e != nil {
		return nil, e
	}
	return a.Seal(header, nil, data, []byte(filepath.Base(path))), nil
}
func openFileData(root *storageKey, path string, data []byte) ([]byte, error) {
	var a cipher.AEAD
	var e error
	if bytes.HasPrefix(data, []byte(recordPrefix)) {
		n := len(recordPrefix) + saltSize
		if len(data) < n {
			return nil, errors.New("本机数据不完整")
		}
		a, e = recordCipher(root, path, data[len(recordPrefix):n])
		data = data[n:]
	} else {
		// Compatibility with AES-GCM records written before v0.17.8.
		a, e = newGCM(root[:])
	}
	if e != nil {
		return nil, e
	}
	return a.Open(nil, nil, data, []byte(filepath.Base(path)))
}
func saveSettings(a *storageKey, path string, data []byte) error {
	if len(data) > settingsLimit-64 {
		return errors.New("配置过大")
	}
	dir := filepath.Dir(path)
	if e := privateDir(dir); e != nil {
		return e
	}
	sealed, e := sealFile(a, path, data)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".reading-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(sealed)
	if e == nil {
		e = f.Sync()
	}
	if err := errors.Join(e, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Migrate existing settings without overwriting encrypted files. Old thumbnails
// can be fetched again and are discarded after the first successful unlock.
func migrateLocal(a *storageKey, dir string) error {
	files, e := os.ReadDir(dir)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, file := range files {
		if !file.Type().IsRegular() || !settingsName.MatchString(file.Name()) || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		old := filepath.Join(dir, file.Name())
		raw, e := readRecord(old, settingsLimit)
		if e != nil {
			return e
		}
		var prior reading
		if json.Unmarshal(raw, &prior) != nil || prior.Rooms == nil {
			continue
		}
		dest := old + ".enc"
		if existing, e := readRecord(dest, settingsLimit); e == nil {
			original, err := openFileData(a, dest, existing)
			if err != nil || string(original) != string(raw) {
				return errors.New("旧版和新版记录冲突")
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		} else if e = saveSettings(a, dest, raw); e != nil {
			return e
		}
		if e = os.Remove(old); e != nil {
			return e
		}
	}
	cache := filepath.Join(dir, stickerFolder)
	st, e := os.Lstat(cache)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	if !st.IsDir() {
		return errors.New("缓存目录不可用")
	}
	entries, e := os.ReadDir(cache)
	if e != nil {
		return e
	}
	for _, f := range entries {
		if f.Type().IsRegular() && cacheName.MatchString(f.Name()) && !strings.HasSuffix(f.Name(), ".enc") {
			if e = os.Remove(filepath.Join(cache, f.Name())); e != nil {
				return e
			}
		}
	}
	return nil
}
