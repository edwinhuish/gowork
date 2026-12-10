'use strict';

// events 模块（EventEmitter）· 最小可用实现
// 来源：Node.js 官方 events 模块语义的裁剪版（本仓库手写，非逐行复制），
// 覆盖插件侧常用面：on/once/off/removeAllListeners/listeners/listenerCount、
// emit（含 return false 语义）、prependListener/prependOnceListener、
// setMaxListeners/getMaxListeners、EventEmitter.defaultMaxListeners。
// 不实现：captureRejections、asyncIterator、on/once（stream 形态）、Aborted 错误。
// 用途：goja 内嵌引擎的 require('events')（engine/nodejs.go 白名单）。

function defaultMaxListeners() { return 10; }

function addListener(emitter, type, listener, prepend, once) {
  if (typeof listener !== 'function') {
    throw new TypeError('listener 必须是函数（' + String(type) + '）');
  }
  let list = emitter._events[type];
  if (list === undefined) {
    emitter._events[type] = once ? { listener, once: true } : listener;
  } else if (typeof list === 'function' || (list && list.listener)) {
    emitter._events[type] = prepend
      ? [once ? { listener, once: true } : listener, list]
      : [list, once ? { listener, once: true } : listener];
  } else {
    if (prepend) list.unshift(once ? { listener, once: true } : listener);
    else list.push(once ? { listener, once: true } : listener);
    const m = emitter._maxListeners || EventEmitter.defaultMaxListeners;
    if (m > 0 && list.length > m) {
      const w = new Error('MaxListenersExceededWarning: ' + list.length + ' 个 ' + String(type) + ' 监听器（上限 ' + m + '）');
      w.name = 'MaxListenersExceededWarning';
      if (typeof console !== 'undefined' && console.warn) console.warn(w.message);
    }
  }
  emitter._eventsCount++;
  return emitter;
}

class EventEmitter {
  constructor() {
    this._events = Object.create(null);
    this._eventsCount = 0;
  }

  setMaxListeners(n) {
    if (typeof n !== 'number' || n < 0 || Number.isNaN(n)) {
      throw new RangeError('setMaxListeners: n 必须是非负数字');
    }
    this._maxListeners = n;
    return this;
  }

  getMaxListeners() {
    return this._maxListeners || EventEmitter.defaultMaxListeners;
  }

  on(type, listener) { return addListener(this, type, listener, false, false); }
  addListener(type, listener) { return this.on(type, listener); }

  once(type, listener) { return addListener(this, type, listener, false, true); }

  prependListener(type, listener) { return addListener(this, type, listener, true, false); }
  prependOnceListener(type, listener) { return addListener(this, type, listener, true, true); }

  off(type, listener) { return this.removeListener(type, listener); }

  removeListener(type, listener) {
    if (typeof listener !== 'function') {
      throw new TypeError('listener 必须是函数');
    }
    const list = this._events[type];
    if (list === undefined) return this;
    if (typeof list === 'function' || (list && list.listener)) {
      const fn = (list && list.listener) ? list.listener : list;
      if (fn !== listener) return this;
      delete this._events[type];
      this._eventsCount--;
      return this;
    }
    const idx = list.findIndex(function (h) {
      const fn = (h && h.listener) ? h.listener : h;
      return fn === listener;
    });
    if (idx < 0) return this;
    list.splice(idx, 1);
    if (list.length === 0) delete this._events[type];
    this._eventsCount--;
    return this;
  }

  removeAllListeners(type) {
    if (type === undefined) {
      this._events = Object.create(null);
      this._eventsCount = 0;
      return this;
    }
    if (this._events[type] !== undefined) {
      delete this._events[type];
      this._eventsCount--;
    }
    return this;
  }

  listeners(type) {
    const list = this._events[type];
    if (list === undefined) return [];
    if (typeof list === 'function') return [list];
    if (list && list.listener) return [list.listener];
    return list.map(function (h) { return (h && h.listener) ? h.listener : h; });
  }

  rawListeners(type) {
    const list = this._events[type];
    if (list === undefined) return [];
    if (typeof list === 'function') return [list];
    if (list && list.listener) return [list];
    return list.slice();
  }

  listenerCount(type) { return this.listeners(type).length; }

  emit(type, ...args) {
    let list = this._events[type];
    if (list === undefined && type === 'error') {
      const err = args[0];
      throw (err instanceof Error) ? err : new Error('Unhandled error. (' + String(err) + ')');
    }
    if (list === undefined) return false;
    if (typeof list === 'function' || (list && list.listener)) list = [list];
    for (const h of list.slice()) {
      // 单条存储时元素就是函数本身（无包装对象）；once 包装对象在 once() 里创建。
      const fn = (h && h.listener) ? h.listener : h;
      if (h && h.once) this.removeListener(type, fn);
      fn.apply(this, args);
    }
    return true;
  }

  eventNames() {
    return Object.keys(this._events);
  }
}

EventEmitter.defaultMaxListeners = defaultMaxListeners();
EventEmitter.prototype.getMaxListeners = EventEmitter.prototype.getMaxListeners;

module.exports = EventEmitter;
module.exports.EventEmitter = EventEmitter;
module.exports.defaultMaxListeners = EventEmitter.defaultMaxListeners;
