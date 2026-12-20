//go:build !windows

package updater

import "errors"

func applyReplace(exe, downloaded string) error {
	return errors.New("当前系统不支持自动替换更新，请前往 Releases 页面手动下载新版本")
}
