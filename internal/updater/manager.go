package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// State 表示自更新状态机所处阶段。
type State uint8

const (
	StateIdle State = iota
	StateChecking
	StateAvailable
	StateDownloading
	StateVerifying
	StateInstalling
	StateError
)

// Snapshot 是状态机对外发布的只读快照，供界面与托盘菜单安全读取。
type Snapshot struct {
	State          State
	CurrentVersion string
	LatestVersion  string
	PublishedAt    string
	Changelog      string
	Progress       float32
	ProgressText   string
	ErrorText      string
	Available      bool
}

// CheckResult 汇报一次更新检查的最终结果。
type CheckResult struct {
	Manual    bool
	HasUpdate bool
	UpToDate  bool
	Manifest  *Manifest
	Err       error
}

// Options 配置 Manager 的版本、依赖与回调。
type Options struct {
	CurrentVersion    string
	CacheDir          string
	SkippedVersion    func() string
	SetSkippedVersion func(version string)
	Fetch             func(ctx context.Context) (*Manifest, error)
	Download          func(ctx context.Context, asset *Asset, cacheDir string, onProgress ProgressFunc) (string, error)
	Apply             func(downloadedPath, wantSHA256 string) error
	OnChange          func(Snapshot)
	OnCheckDone       func(CheckResult)
	OnInstalled       func()
	Log               func(string)
	Location          *time.Location
}

// Manager 是线程安全的自更新状态机：统一协调自动检查、手动检查、跳过、稍后与下载安装流程。
type Manager struct {
	opts   Options
	curVer Semver
	ctx    context.Context
	cancel context.CancelFunc

	mu            sync.Mutex
	state         State
	checking      bool
	manualPending bool
	autoDone      bool
	manifest      *Manifest
	publishedAt   string
	changelog     string
	progress      float32
	progressText  string
	errorText     string
}

// NewManager 创建一个新的自更新状态机。
func NewManager(opts Options) *Manager {
	ver, err := ParseVersion(opts.CurrentVersion)
	if err != nil {
		ver = Semver{}
	}
	if opts.CurrentVersion == "" {
		opts.CurrentVersion = ver.String()
	}
	if opts.Location == nil {
		opts.Location = time.Local
	}
	if opts.Fetch == nil {
		cur := opts.CurrentVersion
		opts.Fetch = func(ctx context.Context) (*Manifest, error) {
			return FetchManifest(ctx, nil, cur, DefaultManifestSources)
		}
	}
	if opts.Download == nil {
		opts.Download = func(ctx context.Context, asset *Asset, cacheDir string, onProgress ProgressFunc) (string, error) {
			return Download(ctx, nil, asset, cacheDir, onProgress)
		}
	}
	if opts.Apply == nil {
		opts.Apply = Apply
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		opts:   opts,
		curVer: ver,
		ctx:    ctx,
		cancel: cancel,
	}
}

// Close 取消所有正在进行的网络请求与下载。
func (m *Manager) Close() {
	m.cancel()
}

// Snapshot 返回当前状态的只读快照。
func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func (m *Manager) snapshotLocked() Snapshot {
	s := Snapshot{
		State:          m.state,
		CurrentVersion: m.curVer.String(),
		Progress:       m.progress,
		ProgressText:   m.progressText,
		ErrorText:      m.errorText,
	}
	if m.manifest != nil {
		s.LatestVersion = m.manifest.Version
		s.PublishedAt = m.publishedAt
		s.Changelog = m.changelog
		s.Available = true
	}
	return s
}

func (m *Manager) clearManifestLocked() {
	m.manifest = nil
	m.publishedAt = ""
	m.changelog = ""
}

func (m *Manager) startCheckLocked() (Snapshot, bool) {
	if m.checking {
		return Snapshot{}, false
	}
	m.checking = true
	m.state = StateChecking
	return m.snapshotLocked(), true
}

func (m *Manager) busyLocked() bool {
	return m.state == StateDownloading || m.state == StateVerifying || m.state == StateInstalling
}

// CheckAuto 发起一次静默自动检查：开发版 0.0.0 直接跳过，每进程最多自动检查一次；
// 若已有检查进行中则直接复用该会话，发现新版本绝不弹窗。
func (m *Manager) CheckAuto() {
	if m.curVer.IsDev() {
		return
	}
	m.mu.Lock()
	if m.autoDone || m.busyLocked() {
		m.mu.Unlock()
		return
	}
	m.autoDone = true
	snap, started := m.startCheckLocked()
	m.mu.Unlock()

	if started {
		m.notifyChange(snap)
		go m.runCheck()
	}
}

// CheckManual 发起一次手动检查：强制刷新并绕过已跳过版本号；
// 若自动检查正在进行中，则复用同一网络会话并在完成后按手动结果反馈。
func (m *Manager) CheckManual() {
	m.mu.Lock()
	if m.busyLocked() {
		m.mu.Unlock()
		return
	}
	m.manualPending = true
	snap, started := m.startCheckLocked()
	m.mu.Unlock()

	if started {
		m.notifyChange(snap)
		go m.runCheck()
	}
}

func (m *Manager) runCheck() {
	manifest, err := m.opts.Fetch(m.ctx)
	snap, res, ok := m.finishCheck(manifest, err)
	if !ok {
		return
	}
	m.notifyChange(snap)
	if m.opts.OnCheckDone != nil {
		m.opts.OnCheckDone(res)
	}
}

func (m *Manager) finishCheck(manifest *Manifest, err error) (Snapshot, CheckResult, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	manual := m.manualPending
	m.checking = false
	m.manualPending = false

	if m.ctx.Err() != nil || m.busyLocked() {
		return Snapshot{}, CheckResult{}, false
	}

	if err != nil {
		m.log("检查更新失败：" + err.Error())
		if m.manifest != nil {
			m.state = StateAvailable
		} else {
			m.state = StateIdle
		}
		return m.snapshotLocked(), CheckResult{Manual: manual, Err: err}, true
	}

	latest, perr := ParseVersion(manifest.Version)
	if perr != nil {
		m.state = StateIdle
		return m.snapshotLocked(), CheckResult{Manual: manual, Err: perr}, true
	}
	if latest.Compare(m.curVer) <= 0 {
		m.clearManifestLocked()
		m.state = StateIdle
		m.errorText = ""
		return m.snapshotLocked(), CheckResult{Manual: manual, UpToDate: true, Manifest: cloneManifest(manifest)}, true
	}

	if !manual && m.currentSkipped() == latest.String() {
		m.clearManifestLocked()
		m.state = StateIdle
		return m.snapshotLocked(), CheckResult{Manual: false}, true
	}

	m.manifest = cloneManifest(manifest)
	m.publishedAt = FormatPublishedAt(manifest.PublishedAt, m.opts.Location)
	m.changelog = CleanChangelog(manifest.Changelog)
	m.state = StateAvailable
	m.errorText = ""
	m.progress = 0
	m.progressText = ""
	m.log("发现新版本 v" + manifest.Version)
	return m.snapshotLocked(), CheckResult{Manual: manual, HasUpdate: true, Manifest: cloneManifest(manifest)}, true
}

func (m *Manager) currentSkipped() string {
	if m.opts.SkippedVersion == nil {
		return ""
	}
	return m.opts.SkippedVersion()
}

// Skip 记录跳过当前新版本，并从待更新状态中移除。
func (m *Manager) Skip() {
	m.mu.Lock()
	if m.busyLocked() || m.manifest == nil {
		m.mu.Unlock()
		return
	}
	ver := m.manifest.Version
	m.clearManifestLocked()
	m.state = StateIdle
	m.errorText = ""
	snap := m.snapshotLocked()
	m.mu.Unlock()

	if m.opts.SetSkippedVersion != nil {
		m.opts.SetSkippedVersion(ver)
	}
	m.log("已跳过版本 v" + ver)
	m.notifyChange(snap)
}

// Dismiss 响应用户点击「稍后」：保留新版本标记以便随时从菜单打开，并清理上次失败文案。
func (m *Manager) Dismiss() {
	m.mu.Lock()
	if m.busyLocked() {
		m.mu.Unlock()
		return
	}
	if m.manifest != nil {
		m.state = StateAvailable
		m.errorText = ""
	}
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notifyChange(snap)
}

// StartDownloadAndInstall 开始下载新版本、再次校验 SHA-256 并应用安装。
func (m *Manager) StartDownloadAndInstall() {
	m.mu.Lock()
	if m.busyLocked() || m.manifest == nil || m.manifest.Assets.Portable == nil {
		m.mu.Unlock()
		return
	}
	asset := *m.manifest.Assets.Portable
	m.state = StateDownloading
	m.progress = 0
	m.progressText = "0%"
	m.errorText = ""
	snap := m.snapshotLocked()
	m.mu.Unlock()

	m.notifyChange(snap)
	go m.runDownloadAndInstall(asset)
}

func (m *Manager) runDownloadAndInstall(asset Asset) {
	path, err := m.opts.Download(m.ctx, &asset, m.opts.CacheDir, m.onDownloadProgress)
	if err != nil {
		m.failInstall("下载失败：" + err.Error())
		return
	}

	m.setPhase(StateVerifying, 1, "100%")
	if err := VerifyFile(path, asset.SHA256); err != nil {
		_ = os.Remove(path)
		m.failInstall("安装前校验失败：" + err.Error())
		return
	}

	m.setPhase(StateInstalling, 1, "100%")
	if err := m.opts.Apply(path, asset.SHA256); err != nil {
		if errors.Is(err, context.Canceled) {
			m.failInstall("安装已取消")
			return
		}
		m.failInstall("安装失败：" + err.Error())
		return
	}

	m.log("更新已就绪，正在重启到新版本")
	if m.opts.OnInstalled != nil {
		m.opts.OnInstalled()
	}
}

func (m *Manager) onDownloadProgress(_, _ int64, pct int) {
	m.mu.Lock()
	if m.state != StateDownloading {
		m.mu.Unlock()
		return
	}
	if pct < 0 {
		m.progress = -1
		m.progressText = ""
	} else {
		m.progress = float32(pct) / 100
		m.progressText = fmt.Sprintf("%d%%", pct)
	}
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notifyChange(snap)
}

func (m *Manager) setPhase(state State, progress float32, text string) {
	m.mu.Lock()
	m.state = state
	m.progress = progress
	m.progressText = text
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notifyChange(snap)
}

func (m *Manager) failInstall(msg string) {
	if m.ctx.Err() != nil {
		return
	}
	m.log(msg)
	m.mu.Lock()
	m.state = StateError
	m.errorText = msg
	snap := m.snapshotLocked()
	m.mu.Unlock()
	m.notifyChange(snap)
}

func (m *Manager) notifyChange(snap Snapshot) {
	if m.opts.OnChange != nil {
		m.opts.OnChange(snap)
	}
}

func (m *Manager) log(msg string) {
	if m.opts.Log != nil {
		m.opts.Log(msg)
	}
}
