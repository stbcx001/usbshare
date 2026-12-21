//go:build !windows

package app

import (
	"errors"
	"fmt"
)

func runInstallerElevated(path string) (uint32, error) {
	return 0, errors.New("仅支持在 Windows 上安装")
}

func shellExecuteRunas(file, params string) error {
	return errors.New("仅支持在 Windows 上提权重启")
}

func messageBox(title, text string) {
	fmt.Printf("[%s] %s\n", title, text)
}
