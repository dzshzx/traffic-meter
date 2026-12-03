//go:build windows

package app

import (
	"github.com/dzshzx/traffic-meter/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// updateWindow 展示发现的新版本信息、更新说明以及下载校验安装进度。
type updateWindow struct {
	a    *app
	win  *mygo.Window
	snap updater.Snapshot
}

func newUpdateWindow(a *app, snap updater.Snapshot) *updateWindow {
	u := &updateWindow{a: a, snap: snap}
	u.win = mygo.NewWindow(mygo.WindowOptions{
		Title:          "检查更新 - Traffic Meter",
		Content:        ui.View(u.view),
		Width:          updateWinWidth,
		Height:         updateWinHeight,
		MinWidth:       updateWinWidth,
		MinHeight:      updateWinHeight,
		MaxWidth:       updateWinWidth,
		MaxHeight:      updateWinHeight,
		UseContentSize: true,
	})
	_ = u.win.SetIcon(AppIcon(256))
	u.win.OnClose(func(*mygo.CloseEvent) { a.updateClosed() })
	return u
}

func (u *updateWindow) show() {
	u.win.Show()
	if u.win.IsMinimized() {
		u.win.Restore()
	}
	u.win.Focus()
	u.win.Invalidate()
}

func (u *updateWindow) refresh(snap updater.Snapshot) {
	u.snap = snap
	u.win.Invalidate()
}

func (u *updateWindow) close() {
	u.win.Close()
}

func (u *updateWindow) view(c *ui.Context) {
	snap := u.snap
	m := updateViewModel{
		CurrentVersion: snap.CurrentVersion,
		LatestVersion:  snap.LatestVersion,
		PublishedAt:    snap.PublishedAt,
		Changelog:      snap.Changelog,
		Phase:          mapUpdatePhase(snap.State),
		Progress:       snap.Progress,
		ProgressText:   snap.ProgressText,
		ErrorText:      snap.ErrorText,
		OnStart:        u.a.updater.StartDownloadAndInstall,
		OnSkip:         u.a.skipUpdate,
		OnLater:        u.a.dismissUpdate,
	}
	buildUpdateView(c, &m)
}

func mapUpdatePhase(s updater.State) updatePhase {
	switch s {
	case updater.StateDownloading:
		return updatePhaseDownloading
	case updater.StateVerifying:
		return updatePhaseVerifying
	case updater.StateInstalling:
		return updatePhaseInstalling
	case updater.StateError:
		return updatePhaseError
	default:
		return updatePhaseAvailable
	}
}
