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
  name: "demo", version: "1.2.3",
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
	if m.Entry != "index.ts" {
		t.Fatalf("entry = %q, want index.ts（目录约定自动发现）", m.Entry)
	}
	if len(m.Permissions) != 1 || m.Permissions[0] != "action:call:crm.*" {
		t.Fatalf("permissions = %v", m.Permissions)
	}
}

// runtime 字段已删除：Parse 对未知字段宽松（json.Unmarshal 默认
// 行为），definePlugin 里遗留的 runtime 键被静默忽略，不影响装载。
func TestEvalIgnoresLegacyRuntimeKey(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": indexImport + `
export default definePlugin({ name: "legacy", version: "1.0.0", runtime: "nodejs" });
`,
	})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("遗留 runtime 键不应炸装载: %v", err)
	}
	if m.Name != "legacy" {
		t.Fatalf("name = %s", m.Name)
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
	// 顶层副作用（console / process）在求值环境里必须安全跳过：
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

// 求值环境是最小裸环境（求值与运行期同引擎 quickjs，但不注入任何宿主能力）：
// bundle 里白名单内置模块标 external 保留 require 调用，而求值环境没有 require
// ——顶层真执行到即失败。顶层 import 并使用内置模块说明有副作用，装载失败是
// 正确行为（未使用的 import 会被 esbuild tree-shake，不触发失败）。
func TestEvalBareEnvRejectsRequire(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": `import { Buffer } from "buffer";
import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";

if (Buffer.isBuffer(1)) throw new Error("unreachable");
export default definePlugin({ name: "bare", version: "1.0.0" });
`,
	})
	_, err := manifest.Eval(root)
	if err == nil {
		t.Fatal("求值环境没有 require：顶层使用内置模块应求值失败")
	}
	if !strings.Contains(err.Error(), "require") {
		t.Fatalf("错误应指向 require 不可用，实际 %v", err)
	}
}

// 裸环境断言：console / process / Buffer / fetch 都未注入（typeof 探测不算
// 引用，不会触发 ReferenceError）。require 无法在 bundle 里探测——esbuild 会把
// 自由标识符 require 重写为自身的 __require 垫片（IIFE 形态恒存在），其不可用
// 由上一条用例覆盖。
func TestEvalBareEnvNoGlobals(t *testing.T) {
	root := writeEvalPlugin(t, map[string]string{
		"index.ts": `import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";
if (typeof console !== "undefined") throw new Error("console 不应注入");
if (typeof process !== "undefined") throw new Error("process 不应注入");
if (typeof Buffer !== "undefined") throw new Error("Buffer 不应注入");
if (typeof fetch !== "undefined") throw new Error("fetch 不应注入");
export default definePlugin({ name: "quiet", version: "0.1.0" });
`,
	})
	m, err := manifest.Eval(root)
	if err != nil {
		t.Fatalf("裸环境不应有宿主全局: %v", err)
	}
	if m.Name != "quiet" {
		t.Fatalf("name = %s", m.Name)
	}
}
