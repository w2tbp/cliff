// cliff — 创作工作台。命令在 internal/cli；这里只是二进制的起点。
package main

import "cliff/internal/cli"

// version 由构建时注入：-ldflags "-X main.version=…"（Makefile / 安装脚本）。
var version = "dev"

func main() {
	cli.Main(version)
}
