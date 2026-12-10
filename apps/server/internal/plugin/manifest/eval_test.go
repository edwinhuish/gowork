package manifest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/app/internal/plugin/manifest"
)

// writeEvalPlugin 写一个插件目录（eval 测试用；files 的键相对插件根）。
func writeEvalPlugin(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const indexImport = `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
`

// good 是最小合法 definePlugin 定义（多数用例的基底）。
func goodSrc(name string) string {
	return indexImport + `
export default definePlugin({ name: "` + name + `", version: "1.0.0" });
`
}

func TestEvalExtractManifest(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": indexImport + `
export default definePlugin({
  name: "demo", version: "1.2.3", runtime: "nodejs",
  permissions: ["action:call:crm.*"],
});
`,
	})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	if m.Name != "demo" || m.Version != "1.2.3" {
		t.Fatalf("name/version = %s/%s, want demo/1.2.3", m.Name, m.Version)
	}
	if m.Runtime != manifest.RuntimeNodeJS {
		t.Fatalf("runtime = %s, want nodejs", m.Runtime)
	}
	if m.Entry != "index.ts" {
		t.Fatalf("entry = %q, want index.ts（目录约定自动发现）", m.Entry)
	}
	if len(m.Permissions) != 1 || m.Permissions[0] != "action:call:crm.*" {
		t.Fatalf("permissions = %v", m.Permissions)
	}
}

func TestEvalDefaultRuntime(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{"index.ts": goodSrc("plain")})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	if m.Runtime != manifest.RuntimeDefault {
		t.Fatalf("runtime = %s, want default", m.Runtime)
	}
}

func TestEvalEntryCandidatesOrder(t *testing.T) {
	// index.js 与 index.ts 同时存在：探测顺序 index.ts → js → cjs → mjs。
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": goodSrc("order"),
		"index.js": goodSrc("order"),
	})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	if m.Entry != "index.ts" {
		t.Fatalf("entry = %s，期望 index.ts（优先级更高）", m.Entry)
	}
}

func TestEvalRejectsInvalidRuntime(t *testing.T) {
	for _, rt := range []string{"goja", "quickjs", "none", "embedded", "inproc", "sandbox"} {
		root := writeEvalPlugin(t, map[string]string{
			"index.ts": indexImport + `
export default definePlugin({ name: "bad", version: "1.0.0", runtime: "` + rt + `" });
`,
		})
		if _, err := manifest.Eval(root); err == nil {
			t.Fatalf("runtime %q 应被 Parse 校验拒绝", rt)
		}
	}
}

func TestEvalRejectsMissingName(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": indexImport + `
export default definePlugin({ version: "0.1.0" });
`,
	})
	if _, err := manifest.Eval(root); err == nil {
		t.Fatal("缺 name 应被 Parse 拒绝")
	}
}

func TestEvalRejectsBadSemver(t *testing.T) {
	for _, ver := range []string{"1.0", "abc", ""} {
		root := writeEvalPlugin(t, map[string]string{
			"index.ts": indexImport + `
export default definePlugin({ name: "bad", version: "` + ver + `" });
`,
		})
		if _, err := manifest.Eval(root); err == nil {
			t.Fatalf("version %q 应被拒绝（semver）", ver)
		}
	}
}

// __manifest 携带已废除字段（手写绕过 definePlugin）→ 拒绝加载。
func TestEvalDeprecatedFieldsRejected(t *testing.T) {
	for _, field := range []string{
		`actions: []`,
		`routes: [{ method: "GET", path: "/hi", action: "a.b" }]`,
		`requires: ["x"]`,
	} {
		root := writeEvalPlugin(t, map[string]string{
			"index.ts": indexImport + `
const m = { name: "bad", version: "1.0.0", ` + field + ` };
m.__manifest = m;
export default m;
`,
		})
		if _, err := manifest.Eval(root); err == nil {
			t.Fatalf("已废除字段 %s 应拒绝加载", field)
		}
	}
}

func TestEvalNoEntryNoSideEffects(t *testing.T) {
	// 顶层副作用（nodejs 外壳 / console）在求值环境里必须安全跳过：
	// 不注入 process / require / console。
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": indexImport + `
const boom = typeof process !== "undefined" ? process.exit(87) : undefined;
export default definePlugin({ name: "quiet", version: "0.1.0", setup() { throw new Error("setup 不应在求值期执行"); } });
`,
	})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	if m.Name != "quiet" {
		t.Fatalf("name = %s", m.Name)
	}
}

func TestEvalRejectsNonDefinePluginExport(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": `export default { onStart() {} };
`,
	})
	if _, err := manifest.Eval(root); err == nil {
		t.Fatal("非 definePlugin 的 default 导出应报错（缺 __manifest）")
	}
}

func TestEvalNoEntryHardError(t *testing.T) {
	// 新包形态：entry 对所有插件必填——只有 public/ 没有 entry 也非法
	//（agent-skills 这类纯静态插件也要有声明来源的 index.ts）。
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := manifest.Eval(root)
	if err == nil {
		t.Fatal("缺 entry 应硬错误")
	}
	if !strings.Contains(err.Error(), "entry") {
		t.Fatalf("错误应指向 entry 缺失，实际 %v", err)
	}
}

func TestEvalPublicDirDetected(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts":     goodSrc("note"),
		"public/x.txt": "hi",
	})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	if m.PublicDir != "public" {
		t.Fatalf("PublicDir = %q", m.PublicDir)
	}
}

// 求值环境注入与运行期同一套 Node 基础能力（nodemod）：插件顶层
// `import { Buffer } from "buffer"` 在装载期求值与运行期行为一致——这条链路
// 曾在求值期报 "Dynamic require of buffer is not supported"（external shim
// 撞上裸 goja），回归锚点。
func TestEvalNodeModuleImport(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": `import { Buffer } from "buffer";
import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";

const enc = Buffer.from("aGVsbG8=", "base64").toString("utf8");
if (enc !== "hello") throw new Error("求值期 Buffer 解码失败: " + enc);

export default definePlugin({ name: "nodemod", version: "1.0.0" });
`,
	})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("顶层 import 白名单模块应能求值: %v", err)
	}
	if m.Name != "nodemod" {
		t.Fatalf("name = %s", m.Name)
	}
}

// 求值期能力面与运行期一致也意味着守门一致：白名单外模块（fs）在求值期
// require 即失败——顶层副作用引用 fs 的插件装载失败，与运行期口径相同。
func TestEvalRejectsOutsideWhitelist(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
try { require("fs"); } catch (e) { throw new Error("fs 应被拒绝: " + e.message); }
export default definePlugin({ name: "guard", version: "1.0.0" });
`,
	})
	if _, err := manifest.Eval(root); err == nil {
		t.Fatal("求值期 require('fs') 应报错")
	}
}
