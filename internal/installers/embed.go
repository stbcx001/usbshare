// Package installers 内嵌随程序分发的服务端/客户端安装包（data 目录下的 MSI / EXE）。
//
// 通过 go:embed 将安装包编入最终 exe，使程序成为单文件交付物：
// 无需把 installers 目录与 exe 放在一起，也能在界面内一键安装工具。
package installers

import (
	"embed"
	"io/fs"
)

//go:embed data
var embedded embed.FS

// FS 返回内嵌安装包的文件系统，根目录即 data 目录。
func FS() fs.FS {
	sub, err := fs.Sub(embedded, "data")
	if err != nil {
		return embedded
	}
	return sub
}
