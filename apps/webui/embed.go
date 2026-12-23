// Package webui 承载 SiteCreator 的业务管理页面与静态资源。
package webui

import (
	"embed"
	"io/fs"
)

//go:embed pages.js styles assets
var content embed.FS

// Assets 返回挂载到 /assets/app/ 的业务资源根目录。
func Assets() fs.FS { return content }
