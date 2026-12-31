package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/zalando/go-keyring"
)

type loginPair struct{ Name, Password string }
type loginPrefs struct {
	savedLogin    loginPair
	rememberLogin bool
}

var loginMarker = regexp.MustCompile("^login-[0-9a-f]{64}$")

func loginPath(site string) (string, error) {
	dir, e := os.UserConfigDir()
	return filepath.Join(dir, "jinhuan-cli", fmt.Sprintf("login-%x", sha256.Sum256([]byte(site)))), e
}
func forgetLogin(path string) error {
	if e := keyring.Delete(keyService, filepath.Base(path)); e != nil && !errors.Is(e, keyring.ErrNotFound) {
		return errors.New("无法删除系统凭据，请解锁后重试")
	}
	if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
		return e
	}
	return nil
}
func saveLogin(site string, pair loginPair) error {
	path, e := loginPath(site)
	if e != nil {
		return e
	}
	if e = privateDir(filepath.Dir(path)); e != nil {
		return e
	}
	// The marker only records opt-in and lets Clear enumerate site entries.
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	created := e == nil
	if created {
		if e = f.Close(); e != nil {
			return e
		}
	} else if !os.IsExist(e) {
		return e
	}
	if _, e = readRecord(path, 0); e != nil {
		return e
	}
	data, e := json.Marshal(pair)
	if e != nil {
		return e
	}
	e = keyring.Set(keyService, filepath.Base(path), base64.StdEncoding.EncodeToString(data))
	if e != nil && created {
		_ = os.Remove(path)
	}
	return e
}
func (m *model) loadLogin() {
	m.loginPrefs = loginPrefs{}
	if m.memoryOnly {
		return
	}
	path, e := loginPath(m.site)
	if e != nil {
		return
	}
	if _, e = readRecord(path, 0); e != nil {
		return
	}
	raw, e := keyring.Get(keyService, filepath.Base(path))
	if errors.Is(e, keyring.ErrNotFound) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if e != nil || err != nil || json.Unmarshal(data, &m.savedLogin) != nil || m.savedLogin.Name == "" || m.savedLogin.Password == "" {
		m.savedLogin = loginPair{}
		m.status = "无法读取已保存的账号密码，请解锁系统凭据库"
		return
	}
	m.rememberLogin = true
	m.input.Model.SetValue(m.savedLogin.Name)
	m.input.CursorEnd()
}
func (m *model) toggleLogin() {
	if m.memoryOnly {
		m.status = "本次为不保存模式"
		return
	}
	if m.rememberLogin {
		if m.savedLogin.Name != "" {
			path, e := loginPath(m.site)
			if e != nil || forgetLogin(path) != nil {
				m.status = "未能删除已保存的凭据，请解锁后重试"
				return
			}
			if m.mode == "password" && m.input.Model.Value() == m.savedLogin.Password {
				m.input.Reset()
			}
		}
		m.savedLogin = loginPair{}
		m.status = "已关闭记住账号密码"
	} else {
		m.status = "登录成功后保存到系统凭据库"
	}
	m.rememberLogin = !m.rememberLogin
}
