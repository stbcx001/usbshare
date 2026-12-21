package app

import (
	"os"
	"strings"
)

// ElevatedRestart 以管理员身份重新启动当前程序，并保留原始命令行参数。
//
// 成功后由调用方安排当前实例退出（/api/restart-admin 会延迟关闭）。
func ElevatedRestart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := make([]string, 0, len(os.Args)-1)
	for _, a := range os.Args[1:] {
		if a == "" || strings.ContainsAny(a, " \t\"") {
			args = append(args, `"`+strings.ReplaceAll(a, `"`, `\"`)+`"`)
		} else {
			args = append(args, a)
		}
	}
	return shellExecuteRunas(exe, strings.Join(args, " "))
}
