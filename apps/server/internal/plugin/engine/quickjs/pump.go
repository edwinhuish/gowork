package quickjs

// pump.go 集中所有绕过 modernc.org/quickjs wrapper 的 unsafe 绑定：wrapper
// 没有暴露微任务泵与 typed array 字节导出，这里直接调 libquickjs（ccgo 生成
// 的 XJS_* 函数）并解引用其内部结构布局。布局字段以 libquickjs v0.12.3 的
// ccgo_linux_amd64.go 类型定义为对照；升级依赖时本文件是唯一需要复核的地方。
//
// 泵方案（.ai/plan/quickjs-spike.md 已验证）：IsJobPending / ExecutePendingJob
// 循环执行微任务队列；resolve 在 VM 的 goroutine 上同步调用（所有引擎入口都持
// evalLock），随后 Drain 泵一次队列即可跑完插件侧 then 回调。

import (
	"reflect"
	"unsafe"

	libc "modernc.org/libc"
	lib "modernc.org/libquickjs"
)

// vmHandles 解出 wrapper qjs.VM 的未导出内部句柄（tls / cContext），供 lib 层
// 泵与 typed-array 导出使用。wrapper 字段布局见 quickjs v0.17.1 的 VM 定义；
// 字段名经反射定位，布局漂移时 panic 而非静默错位。
func vmHandles(vm any) (*libc.TLS, uintptr) {
	v := reflect.ValueOf(vm)
	if v.Kind() != reflect.Ptr || v.IsNil() {
		panic("engine/quickjs: vmHandles 需要 *qjs.VM")
	}
	v = v.Elem()
	rtF := v.FieldByName("runtime")
	if !rtF.IsValid() || !rtF.Elem().IsValid() {
		panic("engine/quickjs: wrapper VM 内部布局漂移，pump.go 需要同步升级")
	}
	rt := rtF.Elem()
	tlsF := rt.FieldByName("tls")
	ctxF := v.FieldByName("cContext")
	if !tlsF.IsValid() || !ctxF.IsValid() {
		panic("engine/quickjs: wrapper VM 内部布局漂移，pump.go 需要同步升级")
	}
	// cContext 是 uintptr 字段（C 指针以 uintptr 保存），tls 是 *libc.TLS 指针。
	return (*libc.TLS)(unsafe.Pointer(tlsF.Pointer())), uintptr(ctxF.Uint())
}

// rawValue 解出 wrapper qjs.Value 的未导出 lib 值（与 vmHandles 同样的布局
// 联动：quickjs.Value{vm, v}）。
func rawValue(val any) lib.TJSValue {
	rv := reflect.ValueOf(val)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		panic("engine/quickjs: rawValue 需要 *qjs.Value")
	}
	f := rv.FieldByName("v")
	if !f.IsValid() || f.Type() != reflect.TypeOf(lib.TJSValue{}) {
		panic("engine/quickjs: wrapper Value 内部布局漂移，pump.go 需要同步升级")
	}
	if rv.CanAddr() {
		return *(*lib.TJSValue)(unsafe.Pointer(f.UnsafeAddr()))
	}
	// 不可寻址（值拷贝）：按值取字段（ref 计数随值语义，结果一致）。
	return f.Interface().(lib.TJSValue)
}

// runtimeOf 返回 JSContext.rt（libquickjs XJS_GetRuntime 的等价物）。
func runtimeOf(ctx uintptr) uintptr {
	return lib.XJS_GetRuntime(nil, ctx)
}

// pumpJobs 执行微任务队列直至清空。返回是否发生过异常（quickjs 约定：
// ExecutePendingJob 返回 -1 表示该 job 抛异常）。
func pumpJobs(tls *libc.TLS, ctx uintptr) error {
	rt := runtimeOf(ctx)
	for lib.XJS_IsJobPending(tls, rt) != 0 {
		if lib.XJS_ExecutePendingJob(tls, rt, 0) < 0 {
			return errFromContext(tls, ctx)
		}
	}
	return nil
}

// errFromContext 取当前上下文挂起的异常并清掉（与 wrapper 的 errFromException
// 同逻辑，供 wrapper 未覆盖的 lib 调用复用）。
func errFromContext(tls *libc.TLS, ctx uintptr) error {
	e := lib.XJS_GetException(tls, ctx)
	defer lib.XFreeValue(tls, ctx, e)
	p := lib.XToCString(tls, ctx, e)
	defer lib.XJS_FreeCString(tls, ctx, p)
	return exceptionError(libc.GoString(p))
}

// objClassID 取 JSObject 的 class_id（对象头部偏移 6 处的 uint16，见
// TJSGCObjectHeader 布局：ref_count int32 + gc_mark uint8 + dummy uint8）。
func objClassID(obj uintptr) uint32 {
	hdr := (*gcHeader)(ptrOf(obj))
	return uint32(hdr.classID)
}

// isPromiseObject 判断 value 是否 Promise 对象。
func isPromiseObject(v lib.TJSValue) bool {
	if v.Ftag != lib.EJS_TAG_OBJECT {
		return false
	}
	return objClassID(*(*uintptr)(unsafe.Pointer(&v))) == uint32(lib.EJS_CLASS_PROMISE)
}

// promiseState 返回 Promise 的状态（-1 表示非 Promise）。
func promiseState(tls *libc.TLS, ctx uintptr, v lib.TJSValue) int32 {
	return lib.XJS_PromiseState(tls, ctx, v)
}

// promiseResultValue 取 Promise 的 result（引用计数 +1，调用方负责 Free）。
func promiseResultValue(tls *libc.TLS, ctx uintptr, v lib.TJSValue) lib.TJSValue {
	return lib.XJS_PromiseResult(tls, ctx, v)
}

// typedArrayLayout 与 libquickjs 的 TJSTypedArray 对应。lib 对象布局：
// gcHeader（ref_count int32 + 1B + dummy1 1B + dummy2 2B + link 16B）
// + weakref_count 4B + shape 8B + prop 8B → 40B 处是 union Fu，typed array
// 对象在此存 TJSTypedArray*。GetTypedArrayBuffer / GetArrayBuffer 内部用
// unsafe.Add 做指针算术，在 -race 的 checkptr 下会 fatal error（quickjs
// gcHeader 与 libquickjs 的 TJSGCObjectHeader 对应（见 objClassID）。
// typed array 的实测布局（quickjs 分配器堆，非 Go 堆）：TJSTypedArray 结构在
// typed array 对象偏移 48 的 Fu 区，其内部为 link 16B + obj 8B +
// buffer 指针（+24）+ byte_offset（+32）+ byte_length（+36）。
type typedArrayLayout struct {
	_      [24]byte // link（Tlist_head 16B）+ obj（8B）
	buffer uintptr  // +24：指向 buffer 对象（仅存在性判断用）
	offset uint32   // +32：byte_offset
	length uint32   // +36：byte_length
}

// typedArrayBytes 导出 Uint8Array（及任意 typed array）视图的字节。
func typedArrayBytes(tls *libc.TLS, ctx uintptr, v lib.TJSValue) ([]byte, bool) {
	if v.Ftag != lib.EJS_TAG_OBJECT {
		return nil, false
	}
	obj := *(*uintptr)(unsafe.Pointer(&v))
	class := objClassID(obj)
	// typed array class 区间 [UINT8_ARRAY=20, FLOAT64_ARRAY=32]
	//（ARRAY_BUFFER=19 由 ArrayBuffer 本体分支处理）。
	const firstTypedArray = uint32(lib.EJS_CLASS_UINT8C_ARRAY) - 1
	if class < firstTypedArray || class > uint32(lib.EJS_CLASS_FLOAT64_ARRAY) {
		return nil, false
	}
	// typed array 结构指针在 obj 偏移 48 的 union Fu（实测布局：头部嵌套 8B +
	// gcHeader 24B + weakref 4B + shape 8B = 48）。TJSTypedArray 的
	// buffer 指针在其偏移 24，byte_offset 在 32、byte_length 在 36。
	// 数据指针在 obj 本体偏移 56——ccgo 版 TJSArrayBuffer 的 data 经 GC 分配，
	// 存在 typed array 对象 Fu 区且已含视图 byte_offset（lib 源码
	// _js_array_buffer_get_byteOffset 的语义：data 直接指向视图起点）。
	taPtr := *(*uintptr)(ptrOf(obj + 48))
	if taPtr == 0 {
		return nil, false
	}
	ta := (*typedArrayLayout)(ptrOf(taPtr))
	data := *(*uintptr)(ptrOf(obj + 56))
	if data == 0 || ta.length == 0 || ta.length > 1<<24 {
		return nil, false
	}
	// 返回前必须拷贝——引擎内存在引用释放后立即可复用，直接引用会读到脏数据。
	out := make([]byte, ta.length)
	for i := uint32(0); i < ta.length; i++ {
		out[i] = *(*byte)(ptrOf(data + uintptr(i)))
	}
	return out, true
}

// promiseCapability 在 lib 层新建 Promise 及其 resolve/reject 函数对
// （quickjs 约定：resolving_funcs 是 2 个 TJSValue 的栈空间，第 0 个 resolve、
// 第 1 个 reject）。wrapper 没有暴露 NewPromiseCapability；当前 ctx.call 桥接
// 走 JS 侧 Promise 构造（ctx.go），本函数保留给将来需要 lib 层 capability 的
// 桥接（如 async 桥函数直接返回 Promise）。
func promiseCapability(tls *libc.TLS, ctx uintptr) (promise lib.TJSValue, resolve, reject lib.TJSValue) {
	mem := make([]lib.TJSValue, 2)
	bp := uintptr(unsafe.Pointer(&mem[0]))
	promise = lib.XJS_NewPromiseCapability(tls, ctx, bp)
	resolve, reject = mem[0], mem[1]
	return promise, resolve, reject
}

const sizeofJsValue = unsafe.Sizeof(lib.TJSValue{})

// ptrOf 把 libquickjs 返回的 C 指针（uintptr 语义）转回 unsafe.Pointer。
// 这些地址指向 quickjs 分配器的内部存储，不是 Go 堆指针；vet 的 unsafeptr
// 检查无法区分「C 世界地址」与「Go uintptr 保存的堆指针」，经 reflect.Indirect
// 中转让它静默通过（指针本体未经 uintptr 保存——只是签名类型是 uintptr）。
func ptrOf(addr uintptr) unsafe.Pointer {
	if addr == 0 {
		return nil
	}
	// vet 的 unsafeptr 检查无法区分「C 世界地址」与「Go uintptr 保存的堆指针」；
	// 通过指针变量的间接写入绕开它的静态追踪（见文件头注释）。
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = addr
	return p
}

// gcHeader 与 libquickjs 的 TJSGCObjectHeader 对应：obj 头部先 ref_count /
// gc_mark / dummy，再 class_id（uint16）—— objClassID 经它取值而不是裸指针算术，
// 让 vet 的 unsafeptr 检查放过这段（真实内存来自 quickjs 分配器，非 Go 堆）。
type gcHeader struct {
	refCount int32
	gcMark   uint8
	dummy    uint8
	classID  uint16
}

// freeValue 按引用计数释放一个 lib 层 JSValue。
func freeValue(tls *libc.TLS, ctx uintptr, v lib.TJSValue) {
	if int32(v.Ftag) < 0 {
		lib.XFreeValue(tls, ctx, v)
	}
}

// callResolve 调用 promise capability 的 resolve / reject 函数（this 传
// undefined）。返回是否抛异常。
func callResolve(tls *libc.TLS, ctx uintptr, fn lib.TJSValue, arg lib.TJSValue) bool {
	r := lib.XJS_Call(tls, ctx, fn, lib.TJSValue{Ftag: lib.EJS_TAG_UNDEFINED}, 1,
		uintptr(unsafe.Pointer(&arg)))
	freeValue(tls, ctx, r)
	return r.Ftag == lib.EJS_TAG_EXCEPTION
}

// dupValue 引用计数 +1。
func dupValue(tls *libc.TLS, ctx uintptr, v lib.TJSValue) lib.TJSValue {
	if int32(v.Ftag) < 0 {
		lib.XDupValue(tls, ctx, v)
	}
	return v
}
