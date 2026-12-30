package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const project = "radish40/jinhuan-cli"
const maxUpdateSize = 64 << 20

type releaseAsset struct {
	Name, Digest string
	Size         int64
}
type releaseInfo struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []releaseAsset
}
type releaseCheck struct {
	release *releaseInfo
	err     error
}
type updateDownload struct {
	asset releaseAsset
	data  []byte
	err   error
}
type maintenance struct {
	autoInstall, installing                      bool
	updateError                                  error
	release                                      *releaseInfo
	memoryOnly, clearOnExit, installed, checking bool
	checkPanel                                   *panel
}

func binaryName() string {
	name := "jinhuan-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

var stableVersion = regexp.MustCompile(`^v[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}$`)

func newer(tag, current string) bool {
	if !stableVersion.MatchString(tag) || !stableVersion.MatchString("v"+current) {
		return false
	}
	parts := strings.Split(current, ".")
	for i, x := range strings.Split(tag[1:], ".") {
		a, _ := strconv.Atoi(x)
		b, _ := strconv.Atoi(parts[i])
		if a != b {
			return a > b
		}
	}
	return false
}
func (r *releaseInfo) asset() (releaseAsset, error) {
	for _, a := range r.Assets {
		if a.Name == binaryName() && a.Size > 0 && a.Size <= maxUpdateSize && strings.HasPrefix(a.Digest, "sha256:") {
			if b, e := hex.DecodeString(a.Digest[7:]); e == nil && len(b) == sha256.Size {
				return a, nil
			}
		}
	}
	return releaseAsset{}, errors.New("此平台没有可校验的更新包")
}

// The chat site's cookies and API endpoints never participate in updates.
func releaseRequest(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "jinhuan-cli/"+version)
	client := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		host := r.URL.Hostname()
		if len(via) > 4 || r.URL.Scheme != "https" || !(host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")) {
			return errors.New("更新地址不受信任")
		}
		return nil
	}}
	resp, e := client.Do(req)
	if e != nil {
		return nil, errors.New("无法连接 GitHub，请稍后重试")
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub 更新请求失败 (%d)", resp.StatusCode)
	}
	return resp.Body, nil
}
func checkRelease(parent context.Context, current string) releaseCheck {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	body, e := releaseRequest(ctx, "https://api.github.com/repos/"+project+"/releases/latest")
	if e != nil {
		return releaseCheck{err: e}
	}
	defer body.Close()
	var r releaseInfo
	if json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(&r) != nil || r.Draft || r.Prerelease || !stableVersion.MatchString(r.Tag) {
		return releaseCheck{err: errors.New("无法验证发布信息")}
	}
	if !newer(r.Tag, current) {
		return releaseCheck{}
	}
	if _, e = r.asset(); e != nil {
		return releaseCheck{err: e}
	}
	return releaseCheck{release: &r}
}
func (r *releaseInfo) download(parent context.Context, current string) updateDownload {
	if !newer(r.Tag, current) || r.Prerelease || r.Draft {
		return updateDownload{err: errors.New("版本不适用")}
	}
	a, e := r.asset()
	if e != nil {
		return updateDownload{err: e}
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	body, e := releaseRequest(ctx, "https://github.com/"+project+"/releases/download/"+r.Tag+"/"+a.Name)
	if e != nil {
		return updateDownload{err: e}
	}
	defer body.Close()
	data, e := io.ReadAll(io.LimitReader(body, a.Size+1))
	return updateDownload{a, data, e}
}

func replaceBinary(path string, body io.Reader, a releaseAsset) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".jinhuan-update-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, a.Size+1))
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if n != a.Size || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != a.Digest {
		return errors.New("更新包校验失败，已保留原版本")
	}
	if e = os.Chmod(f.Name(), 0755); e != nil {
		return e
	}
	if runtime.GOOS != "windows" {
		return os.Rename(f.Name(), path)
	}
	// Windows locks the running image until exit. Move it aside first.
	backup := path + ".jinhuan-previous"
	if _, e = os.Lstat(backup); !errors.Is(e, os.ErrNotExist) {
		return errors.New("旧版仍在使用，请关闭其他客户端后重试")
	}
	if e = os.Rename(path, backup); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return errors.Join(e, os.Rename(backup, path))
	}
	return nil
}
func executablePath() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}
func removePrevious() {
	if runtime.GOOS != "windows" {
		return
	}
	path, e := executablePath()
	if e != nil {
		return
	}
	old := path + ".jinhuan-previous"
	if st, e := os.Lstat(old); e == nil && st.Mode().IsRegular() {
		if info, e := buildinfo.ReadFile(old); e == nil && info.Path == "github.com/"+project {
			_ = os.Remove(old)
		}
	}
}
func autoFile() (string, error) {
	dir, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(dir, "jinhuan-cli", "automatic-updates"), nil
}
func autoEnabled() bool {
	path, e := autoFile()
	if e != nil {
		return false
	}
	b, e := os.ReadFile(path)
	return e == nil && string(b) == "enabled"
}
func setAuto(on bool) error {
	path, e := autoFile()
	if e != nil {
		return e
	}
	if !on {
		return os.Remove(path)
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.WriteString("enabled")
	return errors.Join(e, f.Close())
}
func (m *model) checkUpdates() tea.Cmd {
	if m.checking || m.installing || m.installed {
		return nil
	}
	m.checking = true
	ctx := m.ctx
	return func() tea.Msg { return checkRelease(ctx, version) }
}
func (m *model) downloadUpdate() tea.Cmd {
	if m.installing || m.release == nil || m.installed {
		return nil
	}
	m.installing = true
	r, ctx := m.release, m.ctx
	m.refreshUpdatePanel()
	return func() tea.Msg { return r.download(ctx, version) }
}
func (m *model) finishUpdate(v updateDownload) {
	if !m.installing {
		return
	}
	m.installing = false
	m.updateError = v.err
	if v.err == nil {
		path, e := executablePath()
		if e == nil {
			e = replaceBinary(path, bytes.NewReader(v.data), v.asset)
		}
		m.updateError = e
		if e == nil {
			m.installed = true
			m.release = nil
		}
	}
	m.refreshUpdatePanel()
}
func (m *model) updatesMenu() tea.Cmd {
	m.checkPanel = m.show("客户端更新 · v" + version)
	var cmd tea.Cmd
	if m.release == nil {
		cmd = m.checkUpdates()
	}
	m.refreshUpdatePanel()
	return cmd
}
func (m *model) refreshUpdatePanel() {
	p := m.checkPanel
	if p == nil || m.page != p {
		return
	}
	p.rows = nil
	p.info = ""
	p.pick = 0
	if m.installing || m.checking {
		if m.installing {
			p.info = "正在下载并校验，可返回聊天"
		} else {
			p.info = "正在检查 GitHub…"
		}
		p.add("返回", m.backPanel)
		return
	}
	if m.updateError != nil {
		p.info = m.updateError.Error()
	}
	switch {
	case m.installed:
		p.add("已安装，重新打开程序生效", nil)
		p.add("退出客户端", func() tea.Cmd { return tea.Quit })
	case m.release != nil:
		p.add("下载并安装 "+m.release.Tag, func() tea.Cmd {
			return m.confirm("安装 "+m.release.Tag+"？下次启动生效", func() tea.Cmd {
				m.page = p
				return m.downloadUpdate()
			})
		})
	case m.updateError == nil:
		p.add("已是最新稳定版", nil)
	}
	if !m.installed {
		p.add("重新检查", func() tea.Cmd { cmd := m.checkUpdates(); m.refreshUpdatePanel(); return cmd })
	}
	label := "开启自动安装"
	if m.autoInstall {
		label = "关闭自动安装"
	}
	p.add(label, func() tea.Cmd {
		return m.confirm(label+"？", func() tea.Cmd {
			if e := setAuto(!m.autoInstall); e != nil {
				return m.report(e)
			}
			m.autoInstall = !m.autoInstall
			m.page = p
			if m.autoInstall && m.release != nil {
				return m.downloadUpdate()
			}
			m.refreshUpdatePanel()
			return nil
		})
	})
	m.detailRows(p, "GitHub · "+project+"\n启动时检查稳定版，开启自动安装后下载并校验 SHA-256，替换当前程序，下次启动生效。")
}
