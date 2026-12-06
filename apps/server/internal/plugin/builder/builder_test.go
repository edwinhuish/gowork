package builder_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/app/internal/plugin/builder"
)

func TestBuildIIFE(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "index.js")
	src := `
import { helper } from "./helper.js";
__plugin.actions["x.y"] = function (p) { return JSON.stringify({ v: helper() }); };
export function onInit(ctx) { return null; }
`
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "helper.js"), []byte(`export const helper = () => 42;`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := builder.Build(dir, "index.js")
	if err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if !strings.Contains(string(res.Bundle), "__plugin") {
		t.Fatal("产物应是 IIFE，带 globalName __plugin")
	}
	if len(res.EntrySHA256) != 64 {
		t.Fatalf("entry 摘要长度不对: %s", res.EntrySHA256)
	}
}

func TestBuildNodeRefFails(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "index.js")
	if err := os.WriteFile(entry, []byte(`import fs from "node:fs"; export default {};`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Build(dir, "index.js"); err == nil {
		t.Fatal("引用 node:* 应构建期报错")
	}
}
