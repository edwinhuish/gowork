// dumpcaps 输出插件能力目录的完整 JSON（reserved + capabilities），供核对
// sdk.d.ts 生成与能力文档。极薄命令：目录正本在 internal/plugin/capabilities。
package main

import (
	"fmt"

	"example.com/app/internal/plugin/capabilities"
)

func main() {
	fmt.Print(capabilities.CatalogJSON())
}
