// Package web 内嵌一体式 Web GUI 的静态资源。
package web

import "embed"

//go:embed static
var static embed.FS

// StaticFS 返回静态资源文件系统（根为 static 目录）。
func StaticFS() embed.FS { return static }

// IndexHTML 返回首页内容。
func IndexHTML() []byte {
	data, _ := static.ReadFile("static/index.html")
	return data
}
