package engine_test

import (
	"testing"
)

// nodeModulesBundle 直接构造响应帧协议 bundle（不经 builder——builder 的
// external 链路回归在 host_test / sdk 包做）。验证 require 白名单各模块与
// 全局 Buffer、console printer。
const nodeModulesBundle = `
var out = {};
try {
  var Buffer = require("buffer").Buffer;
  out.buffer = Buffer.from("aGVsbG8=", "base64").toString("utf8");
  out.globalBuffer = (typeof Buffer !== "undefined");
} catch (e) { out.buffer = "ERR:" + e.message; }
try {
  var util = require("util");
  out.util = util.format("%s-%d", "x", 42);
} catch (e) { out.util = "ERR:" + e.message; }
try {
  var u = new (require("url").URL)("https://example.com/p?x=1");
  out.url = u.pathname + "|" + u.searchParams.get("x");
} catch (e) { out.url = "ERR:" + e.message; }
try {
  var EE = require("events");
  var ee = new EE();
  var got = "";
  ee.on("ping", function (v) { got += v; });
  ee.once("ping", function (v) { got += "!" + v; });
  ee.emit("ping", "a");
  ee.emit("ping", "b"); // once 已移除，只 on 命中
  out.events = got + "|" + ee.listenerCount("ping"); // "a!a|1" 后 emit b 得 "a!ab|1"
} catch (e) { out.events = "ERR:" + e.message; }
try {
  var assert = require("assert");
  assert.throws(function () { throw new Error("x"); }, Error);
  try { assert.throws(function () {}, Error); out.assert = "ERR:no-throw"; }
  catch (e) { out.assert = "throws-ok"; }
} catch (e) { out.assert = "ERR:" + e.message; }
try {
  var NB = require("node:buffer").Buffer;
  out.nodePrefix = NB.alloc(2).length;
} catch (e) { out.nodePrefix = "ERR:" + e.message; }
try {
  require("fs"); out.fs = "ERR:no-throw";
} catch (e) { out.fs = "denied"; }
try {
  require("process"); out.process = "ERR:no-throw";
} catch (e) { out.process = "denied"; }
out.consoleShape = (typeof console.log === "function" && typeof console.error === "function") ? "ok" : "missing";

__plugin.onRequest = function () {
  return { status: 200, headers: {}, body: JSON.stringify(out) };
};
`

func TestNodeModulesAvailable(t *testing.T) {
	rt := initTestRuntime(t, nodeModulesBundle)
	frame, _, err := rt.InvokeHTTP(t.Context(), `{"path":"/x","method":"GET","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP: %v", err)
	}
	_, _, _, body := frameOf(t, frame)
	m := respJSON(t, body)
	for k, want := range map[string]any{
		"buffer":       "hello",
		"globalBuffer": true,
		"util":         "x-42",
		"url":          "/p|1",
		"events":       "a!ab|1",
		"assert":       "throws-ok",
		"nodePrefix":   float64(2),
		"fs":           "denied",
		"process":      "denied",
		"consoleShape": "ok",
	} {
		if m[k] != want {
			t.Errorf("%s = %v, want %v", k, m[k], want)
		}
	}
}

// require 白名单外模块的报错要清晰（不静默 undefined）。
func TestRequireOutsideWhitelistFails(t *testing.T) {
	rt := initTestRuntime(t, `
try { require("http"); __plugin.onRequest = function(){ return {status:500, headers:{}, body:"no-throw"}; }; }
catch (e) { __plugin.onRequest = function(){ return {status:200, headers:{}, body: e.message.indexOf("白名单") >= 0 ? "clear" : "unclear:"+e.message}; }; }
`)
	frame, _, err := rt.InvokeHTTP(t.Context(), `{"path":"/x","method":"GET","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("InvokeHTTP: %v", err)
	}
	_, _, _, body := frameOf(t, frame)
	if body != "clear" {
		t.Fatalf("require('http') 报错不清晰: %s", body)
	}
}

// timer 桩不受影响（计时器不引入 eventloop，回归锚点）。
func TestTimersStillStubs(t *testing.T) {
	rt := initTestRuntime(t, `
__plugin.onRequest = function () {
  var h = setTimeout(function(){ throw new Error("timer fired"); }, 0);
  clearTimeout(h);
  return { status: 200, headers: {}, body: "ok" };
};
`)
	_, _, err := rt.InvokeHTTP(t.Context(), `{"path":"/x","method":"GET","query":{},"headers":{},"body":""}`)
	if err != nil {
		t.Fatalf("计时器桩被破坏: %v", err)
	}
}
