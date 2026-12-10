package builder

// nodejs 外壳（正本 plugin-dev.md 3/6/9.1 节）：nodejs 插件的启动样板由
// builder 注入，插件源码只写 definePlugin。外壳执行 BuildNodeBundle 产物
// （CJS，entry 导出即本文件 module.exports；__plugin_exports 兜底保留给手工
// 拼接形态），对接 SDK 的 CompiledPlugin 契约：
//
//  1. init：绑定运行上下文（basePath 空 = 宿主已剥前缀；pluginDir = 子进程
//     工作目录 = 插件包根）并执行 setup（注册路由 / 中间件 / 钩子 / 反代表）；
//  2. start：串行执行 start 钩子（正本 9.2 事件表；抛错即装载失败）；
//  3. 起本机回环 HTTP 服务：把进来的请求转成过桥 HTTPRequest 调
//     plugin.dispatch，把返回的 Response 写回（body 字符串直写、
//     Uint8Array/ArrayBuffer 写 Buffer、file 读插件包内文件流式直写）；
//     宿主把 /x/<name>/* 整段转发到这里（nodejs 无普通路由语义，全部经
//     dispatch 自行裁决，与 default 形态同一条代码路径）；
//  4. 监听成功后向 stdout 写通知行 GOWORK_PLUGIN_ENDPOINT <url>（宿主
//     node.endpointWriter 解析；协议见 plugins.md 8.5 节）；
//  5. SIGTERM / SIGINT → stop（逆序 stop 钩子）→ 关服务 → 退出 0。
//
// ES 纪律：本文件是原样拼接进产物的 JS 字符串，不经 TS 编译；node ≥ 18 可用
// 语法即可（http/fs/promises、可选链都行——产物在真 node 里跑，没有 goja 约束）。
const nodeShellJS = `;(function () {
  'use strict';
  // CJS 产物没有 IIFE 的 globalName：entry 的导出就是本文件的 module.exports
  // （外壳拼接在 bundle 之后，同一模块作用域）。__plugin_exports 兜底保留给
  // 手工拼接的非 CJS 形态。
  var exportsRoot = typeof __plugin_exports !== 'undefined' ? __plugin_exports
    : (typeof module !== 'undefined' && module.exports ? module.exports : null);
  var plugin = exportsRoot && exportsRoot.default ? exportsRoot.default : exportsRoot;
  if (!plugin || typeof plugin.init !== 'function') {
    process.stderr.write('[plugin-shell] 插件入口缺少 definePlugin 产物（CompiledPlugin 契约）\n');
    process.exit(1);
    return;
  }

  var http = require('http');
  var fs = require('fs');
  var path = require('path');

  var pluginDir = process.cwd();
  var server = null;
  var stopping = false;

  // 动作调用桥（host.go「nodejs 动作调用通道」）：宿主装载时经环境变量下发
  // 回环端点与令牌，这里注入 __plugin.call（goja 形态由宿主直接注入，形状一致）。
  // 无环境变量 = 宿主没起通道（无登记动作 / 起失败）：SDK 侧按不可用拒绝。
  if (process.env.GOWORK_BRIDGE_URL && process.env.GOWORK_BRIDGE_TOKEN) {
    var bridgeURL = process.env.GOWORK_BRIDGE_URL;
    var bridgeToken = process.env.GOWORK_BRIDGE_TOKEN;
    globalThis.__plugin = {
      call: function (action, payloadJSON) {
        return new Promise(function (resolve, reject) {
          var u = bridgeURL + '?plugin=' + encodeURIComponent(process.env.GOWORK_PLUGIN_NAME || '');
          var data = JSON.stringify({ action: action, payload: payloadJSON == null ? {} : JSON.parse(payloadJSON) });
          var req = http.request(u, {
            method: 'POST',
            headers: {
              'Content-Type': 'application/json',
              'Content-Length': Buffer.byteLength(data),
              'X-Bridge-Token': bridgeToken,
            },
            timeout: 10000,
          }, function (res) {
            var chunks = [];
            res.on('data', function (c) { chunks.push(c); });
            res.on('end', function () {
              var text = Buffer.concat(chunks).toString('utf8');
              if (res.statusCode !== 200) {
                reject(new Error(text || ('bridge call failed: ' + res.statusCode)));
                return;
              }
              resolve(text);
            });
          });
          req.on('error', reject);
          req.on('timeout', function () { req.destroy(new Error('bridge call 超时')); });
          req.end(data);
        });
      },
    };
  }

  var logger = {
    debug: function () {},
    info: function () { var s = Array.prototype.slice.call(arguments).join(' '); process.stderr.write('[plugin] ' + s + '\n'); },
    warn: function () { var s = Array.prototype.slice.call(arguments).join(' '); process.stderr.write('[plugin:warn] ' + s + '\n'); },
    error: function () { var s = Array.prototype.slice.call(arguments).join(' '); process.stderr.write('[plugin:error] ' + s + '\n'); },
  };

  function readBody(req) {
    return new Promise(function (resolve, reject) {
      var chunks = [];
      var size = 0;
      req.on('data', function (c) {
        size += c.length;
        if (size > 1024 * 1024) { // 与宿主 payload 上限一致；nodejs 外壳同样守门
          reject(new Error('请求体超过 1MB 上限'));
          req.destroy();
          return;
        }
        chunks.push(c);
      });
      req.on('end', function () { resolve(Buffer.concat(chunks).toString('utf8')); });
      req.on('error', reject);
    });
  }

  function statusText(code) {
    var map = { 200: 'OK', 201: 'Created', 204: 'No Content', 301: 'Moved Permanently', 302: 'Found', 304: 'Not Modified', 400: 'Bad Request', 401: 'Unauthorized', 403: 'Forbidden', 404: 'Not Found', 405: 'Method Not Allowed', 409: 'Conflict', 413: 'Payload Too Large', 415: 'Unsupported Media Type', 422: 'Unprocessable Entity', 429: 'Too Many Requests', 500: 'Internal Server Error', 501: 'Not Implemented', 502: 'Bad Gateway', 503: 'Service Unavailable', 504: 'Gateway Timeout' };
    return map[code] || 'Unknown';
  }

  // 把 dispatch 返回的 Response 写回 node 响应（过桥协议：body 字符串直写、
  // 字节直写、file 读插件包内文件；超 1MB 的 file 不设长度分块流式）。
  function writeResponse(res, out) {
    var headers = (out && out.headers) || {};
    Object.keys(headers).forEach(function (k) {
      if (k.toLowerCase() === 'set-cookie') return; // 会话 cookie 不透传
      try { res.setHeader(k, headers[k]); } catch (e) { /* 非法头忽略 */ }
    });
    var status = out && typeof out.status === 'number' ? out.status : 500;
    if (status < 200 || status > 599) status = 500;
    res.statusCode = status;

    var file = out && typeof out.file === 'string' ? out.file : null;
    if (file) {
      var safe = path.normalize(file).replace(/^(\.\.(\/|\\|$))+/, '');
      var full = path.join(pluginDir, safe);
      if (!full.startsWith(pluginDir)) { // 穿越拒绝
        res.statusCode = 500;
        res.setHeader('Content-Type', 'application/json; charset=utf-8');
        res.end(JSON.stringify({ message: 'internal error' }));
        return;
      }
      var stream = fs.createReadStream(full);
      stream.on('error', function () {
        if (!res.headersSent) {
          res.statusCode = 500;
          res.setHeader('Content-Type', 'application/json; charset=utf-8');
        }
        res.end(JSON.stringify({ message: 'internal error' }));
      });
      stream.pipe(res);
      return;
    }

    var body = out ? out.body : undefined;
    if (body === undefined || body === null) { res.end(); return; }
    if (typeof body === 'string') { res.end(body); return; }
    if (body instanceof Uint8Array) { res.end(Buffer.from(body)); return; }
    if (body instanceof ArrayBuffer) { res.end(Buffer.from(new Uint8Array(body))); return; }
    res.end();
  }

  function handleRequest(req, res) {
    Promise.resolve()
      .then(function () { return readBody(req); })
      .then(function (bodyText) {
        var u = req.url || '/';
        var qIdx = u.indexOf('?');
        var pathname = qIdx >= 0 ? u.slice(0, qIdx) : u;
        var search = qIdx >= 0 ? u.slice(qIdx + 1) : '';
        var query = {};
        if (search) {
          search.split('&').forEach(function (kv) {
            if (!kv) return;
            var eq = kv.indexOf('=');
            var k = eq >= 0 ? kv.slice(0, eq) : kv;
            var v = eq >= 0 ? kv.slice(eq + 1) : '';
            try { k = decodeURIComponent(k); } catch (e) {}
            try { v = decodeURIComponent(v); } catch (e) {}
            if (!query[k]) query[k] = [];
            query[k].push(v);
          });
        }
        var headers = {};
        Object.keys(req.headers).forEach(function (k) {
          if (k === 'cookie') return; // 会话 cookie 不透传（与宿主反代同规矩）
          var v = req.headers[k];
          headers[k] = Array.isArray(v) ? v.join(', ') : String(v);
        });
        return plugin.dispatch({
          method: req.method || 'GET',
          path: pathname,
          url: u,
          query: query,
          headers: headers,
          body: bodyText || '',
        });
      })
      .then(function (out) { writeResponse(res, out); })
      .catch(function () {
        if (!res.headersSent) {
          res.statusCode = 500;
          res.setHeader('Content-Type', 'application/json; charset=utf-8');
        }
        try { res.end(JSON.stringify({ message: 'internal error' })); } catch (e) {}
      });
  }

  function notify(url) {
    process.stdout.write('GOWORK_PLUGIN_ENDPOINT ' + url + '\n');
  }

  function shutdown() {
    if (stopping) return;
    stopping = true;
    Promise.resolve()
      .then(function () { return plugin.stop(); })
      .catch(function () {})
      .then(function () {
        if (server) {
          server.close(function () { process.exit(0); });
          // 兜底：连接未排干也退出（stop 钩子已完成，插件语义已闭环）。
          setTimeout(function () { process.exit(0); }, 3000).unref();
        } else {
          process.exit(0);
        }
      });
  }

  Promise.resolve()
    .then(function () {
      return plugin.init({ basePath: '', pluginDir: pluginDir, logger: logger });
    })
    .then(function () { return plugin.start(); })
    .then(function () {
      return new Promise(function (resolve, reject) {
        server = http.createServer(handleRequest);
        server.on('error', reject);
        // 端口 0：由 OS 分配空闲回环端口，宿主从通知行拿到真实地址。
        server.listen(0, '127.0.0.1', function () {
          var addr = server.address();
          if (!addr || typeof addr === 'string') { reject(new Error('监听地址异常')); return; }
          notify('http://127.0.0.1:' + addr.port);
          resolve();
        });
      });
    })
    .catch(function (err) {
      process.stderr.write('[plugin-shell] 启动失败: ' + (err && err.message ? err.message : String(err)) + '\n');
      process.exit(1);
    });

  process.on('SIGTERM', shutdown);
  process.on('SIGINT', shutdown);
})();
`
