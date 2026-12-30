package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

const keyService = "jinhuan-cli"
const keyAccount = "local-data-v1"

func localCipher(dir string) (cipher.AEAD, error) {
	encoded, e := keyring.Get(keyService, keyAccount)
	if errors.Is(e, keyring.ErrNotFound) {
		// Never silently replace a lost key for an existing encrypted account.
		if files, _ := os.ReadDir(dir); len(files) > 0 {
			for _, f := range files {
				if strings.HasSuffix(f.Name(), ".json.enc") {
					return nil, errors.New("本机数据密钥不可用")
				}
			}
		}
		key := make([]byte, 32)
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
	if e != nil || len(key) != 32 {
		return nil, errors.New("本机密钥不可用")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func sealFile(a cipher.AEAD, path string, data []byte) []byte {
	return a.Seal(nil, nil, data, []byte(filepath.Base(path)))
}
func openFileData(a cipher.AEAD, path string, data []byte) ([]byte, error) {
	return a.Open(nil, nil, data, []byte(filepath.Base(path)))
}
func saveSettings(a cipher.AEAD, path string, data []byte) error {
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".reading-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(sealFile(a, path, data))
	if err := errors.Join(e, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Migrate existing settings without overwriting encrypted files. Old thumbnails
// can be fetched again and are discarded after the first successful unlock.
func migrateLocal(a cipher.AEAD, dir string) error {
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
		raw, e := os.ReadFile(old)
		if e != nil {
			return e
		}
		var prior reading
		if json.Unmarshal(raw, &prior) != nil || prior.Rooms == nil {
			continue
		}
		dest := old + ".enc"
		if existing, e := os.ReadFile(dest); e == nil {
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
