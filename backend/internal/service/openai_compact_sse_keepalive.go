package service

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

// openAIResponsesSSEKeepaliveKey 存放 Responses 请求的下游 SSE 预输出心跳器。
const openAIResponsesSSEKeepaliveKey = "openai_responses_sse_keepalive"

// Keep the historical compact key available while both paths share the
// Responses keepalive implementation.
const openAICompactSSEKeepaliveKey = openAIResponsesSSEKeepaliveKey

const (
	openAINvidiaResponsesStreamKey         = "openai_nvidia_responses_stream"
	openAINvidiaResponsesBusinessOutputKey = "openai_nvidia_responses_business_output"
)

// MarkOpenAINvidiaResponsesStream records the request scope for the NVIDIA
// Responses-to-Chat-Completions bridge. The marker is deliberately separate
// from keepalive bytes: comments are liveness traffic, not business output.
func MarkOpenAINvidiaResponsesStream(c *gin.Context) {
	if c == nil {
		return
	}
	c.Set(openAINvidiaResponsesStreamKey, true)
	c.Set(openAINvidiaResponsesBusinessOutputKey, false)
}

// MarkOpenAINvidiaResponsesBusinessOutput records that the first downstream
// Responses business event has been written.
func MarkOpenAINvidiaResponsesBusinessOutput(c *gin.Context) {
	if c == nil {
		return
	}
	if IsOpenAINvidiaResponsesStream(c) {
		c.Set(openAINvidiaResponsesBusinessOutputKey, true)
	}
}

// IsOpenAINvidiaResponsesStream reports whether the request uses the NVIDIA
// Responses-to-Chat-Completions streaming bridge.
func IsOpenAINvidiaResponsesStream(c *gin.Context) bool {
	if c == nil {
		return false
	}
	value, ok := c.Get(openAINvidiaResponsesStreamKey)
	stream, _ := value.(bool)
	return ok && stream
}

// IsOpenAINvidiaResponsesStreamBeforeBusinessOutput is true only while the
// NVIDIA Responses stream is waiting for its first business event.
func IsOpenAINvidiaResponsesStreamBeforeBusinessOutput(c *gin.Context) bool {
	if !IsOpenAINvidiaResponsesStream(c) {
		return false
	}
	value, ok := c.Get(openAINvidiaResponsesBusinessOutputKey)
	if !ok {
		return true
	}
	businessOutput, _ := value.(bool)
	return !businessOutput
}

// openAICompactSSEKeepaliveAccountingKey 存放同一请求内所有心跳器共享的累计
// 注释字节数。/v1/responses 透传路径每次尝试进入流式循环都会新建心跳器并覆盖
// openAICompactSSEKeepaliveKey，而旧实例写出的注释仍留在底层 writer 的 Size
// 里；若只扣除当前实例的字节，failover 后的下一次尝试会把上一次尝试的心跳
// 误判为语义输出，从而放弃换号。
const openAICompactSSEKeepaliveAccountingKey = "openai_compact_sse_keepalive_accounting"

// openAICompactSSEKeepaliveAccounting 是请求级心跳字节计数，跨心跳器实例共享。
type openAICompactSSEKeepaliveAccounting struct {
	bytes atomic.Int64
}

func (a *openAICompactSSEKeepaliveAccounting) add(n int) {
	if a != nil && n > 0 {
		a.bytes.Add(int64(n))
	}
}

func (a *openAICompactSSEKeepaliveAccounting) load() int {
	if a == nil {
		return 0
	}
	return int(a.bytes.Load())
}

// openAICompactSSEKeepalive 在 compact 上游 unary 等待期间向下游写 SSE 注释行
// 心跳。上游 /responses/compact 在模型处理期间不发送任何字节（大上下文可长达
// 数分钟），下游若经过反向代理（Nginx/Cloudflare Tunnel 等），零字节静默会触发
// 代理的空闲/读超时并掐断连接，Codex 只会盲目重连并重复消耗上游 compact
// 配额（#3887）。SSE 注释行在 eventsource 解析层被直接忽略，不会进入客户端
// 事件流。
//
// 首拍延迟一个 interval：绝大多数硬错误（鉴权/参数/限流）在此之前返回，仍走
// 原 JSON+状态码链路（Codex 按 HTTP 状态码重试）；首拍之后状态码固化为 200，
// 后续错误由写回方降级为 response.failed 流内终止事件。
type openAIResponsesSSEKeepalive struct {
	mu                     sync.Mutex
	writer                 gin.ResponseWriter
	interval               time.Duration
	started                bool
	stopped                bool
	lastWriteAt            time.Time
	externalCommentPending bool
	// bytes 是心跳已写出的注释字节数。心跳不构成语义响应，handler 的
	// "Forward 期间是否已写响应"判定（failover 放弃换号的依据）必须扣除
	// 这部分字节，见 OpenAICompactKeepaliveAdjustedWrittenSize。
	accounting *openAICompactSSEKeepaliveAccounting
	stop       chan struct{}
}

type openAICompactSSEKeepalive = openAIResponsesSSEKeepalive

// StartOpenAICompactSSEKeepalive 为已标记 body-signal 客户端流式的 compact
// 请求启动下游心跳，返回幂等的停止函数。interval<=0 或请求未标记时为 no-op。
//
// 同时把 c.Writer 替换为 openAICompactKeepaliveWriter：请求 goroutine 的任何
// 响应构造都会先在心跳互斥锁下停拍，未被显式拦截的写回路径（如 Forward
// 内部的本地拒绝）也不会与心跳 goroutine 产生数据竞争或字节交错。
func StartOpenAICompactSSEKeepalive(c *gin.Context, interval time.Duration) func() {
	if !openAICompactClientWantsStream(c) {
		return func() {}
	}
	return startOpenAISSEKeepalive(c, interval)
}

// startOpenAISSEKeepalive 是不检查 compact 标记的内部入口，供【已经确定处于
// SSE 流式上下文】的调用方使用（例如 /v1/responses 透传：进入流式循环时上游
// 已返回 text/event-stream，SSE 响应头也已设好）。
//
// 心跳字节由 OpenAICompactKeepaliveAdjustedWrittenSize 统一排除，因此不会污染
// "是否已向客户端写出语义响应"的 failover 判定（见 #3887）。
func startOpenAISSEKeepalive(c *gin.Context, interval time.Duration) func() {
	if c == nil || c.Writer == nil || interval <= 0 {
		return func() {}
	}
	return StartOpenAIResponsesSSEKeepalive(c, interval)
}

// StartOpenAIResponsesSSEKeepalive 为已完成校验的 Responses 流式请求启动预输出
// 心跳。调用方负责限定平台与 stream:true；已有心跳时为 no-op。
func StartOpenAIResponsesSSEKeepalive(c *gin.Context, interval time.Duration) func() {
	if c == nil || c.Writer == nil || interval <= 0 {
		return func() {}
	}
	if value, ok := c.Get(openAIResponsesSSEKeepaliveKey); ok {
		previous, valid := value.(*openAIResponsesSSEKeepalive)
		if !valid || previous == nil {
			return func() {}
		}
		previous.mu.Lock()
		stopped := previous.stopped
		previous.mu.Unlock()
		if !stopped {
			return func() {}
		}
		if writer, ok := c.Writer.(*openAIResponsesKeepaliveWriter); ok && writer.k == previous {
			c.Writer = writer.ResponseWriter
		}
	}
	originalWriter := c.Writer
	k := &openAIResponsesSSEKeepalive{
		writer:     originalWriter,
		accounting: openAICompactSSEKeepaliveAccountingFor(c),
		interval:   interval,
		stop:       make(chan struct{}),
	}
	c.Set(openAIResponsesSSEKeepaliveKey, k)
	wrappedWriter := &openAIResponsesKeepaliveWriter{ResponseWriter: originalWriter, k: k}
	c.Writer = wrappedWriter

	var reqDone <-chan struct{}
	if c.Request != nil {
		reqDone = c.Request.Context().Done()
	}
	go func() {
		timer := time.NewTimer(interval)
		defer timer.Stop()
		for {
			select {
			case <-k.stop:
				return
			case <-reqDone:
				return
			case <-timer.C:
			}
			if !k.beat() {
				return
			}
			timer.Reset(interval)
		}
	}()
	return func() {
		k.Stop()
		// Do not leave a pooled middleware writer reachable through the compact
		// wrapper after the request finishes.
		if current, ok := c.Writer.(*openAIResponsesKeepaliveWriter); ok && current == wrappedWriter {
			c.Writer = originalWriter
		}
	}
}

// beat 在锁内提交（首次）响应头并写出一条 SSE 注释行；返回 false 表示心跳已
// 停止或下游写入失败，goroutine 应退出。
func (k *openAIResponsesSSEKeepalive) beat() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.stopped {
		return false
	}
	return k.writeBeatLocked()
}

func (k *openAIResponsesSSEKeepalive) writeBeatLocked() bool {
	if !k.started {
		if !k.writer.Written() {
			header := k.writer.Header()
			header.Set("Content-Type", "text/event-stream")
			header.Set("Cache-Control", "no-cache")
			header.Set("Connection", "keep-alive")
			header.Set("X-Accel-Buffering", "no")
			k.writer.WriteHeader(http.StatusOK)
		}
		k.started = true
	}
	n, err := k.writer.Write([]byte(": keepalive\n\n"))
	k.accounting.add(n)
	k.lastWriteAt = time.Now()
	if err != nil {
		k.stopped = true
		return false
	}
	k.writer.Flush()
	return true
}

func (k *openAIResponsesSSEKeepalive) writeExternalComment(data []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.stopped {
		return k.writer.Write(data)
	}
	if !k.started {
		if !k.writer.Written() {
			header := k.writer.Header()
			header.Set("Content-Type", "text/event-stream")
			header.Set("Cache-Control", "no-cache")
			header.Set("Connection", "keep-alive")
			header.Set("X-Accel-Buffering", "no")
			k.writer.WriteHeader(http.StatusOK)
		}
		k.started = true
	}
	n, err := k.writer.Write(data)
	k.accounting.add(n)
	k.lastWriteAt = time.Now()
	k.externalCommentPending = true
	if err != nil {
		k.stopped = true
	}
	return n, err
}

// Stop 停止心跳；幂等，可与写回路径并发调用。
func (k *openAIResponsesSSEKeepalive) Stop() {
	k.mu.Lock()
	k.markStoppedLocked()
	k.mu.Unlock()
}

func (k *openAIResponsesSSEKeepalive) markStoppedLocked() {
	if k.stopped {
		return
	}
	k.stopped = true
	close(k.stop)
}

// StopOpenAICompactSSEKeepaliveCommitted 停止当前请求的 compact 心跳（若有）
// 并报告响应头是否已被心跳提交为 200。写回方以此决定继续走原 JSON/状态码
// 链路，还是降级为流内终止事件。调用后不会再有心跳字节写出，且经由互斥锁
// 与心跳 goroutine 建立 happens-before，调用方可安全接管 ResponseWriter。
func StopOpenAICompactSSEKeepaliveCommitted(c *gin.Context) bool {
	return StopOpenAIResponsesSSEKeepaliveCommitted(c)
}

// StopOpenAIResponsesSSEKeepaliveCommitted 停止当前 Responses 预输出心跳并报告
// 是否已经提交 SSE 响应。
func StopOpenAIResponsesSSEKeepaliveCommitted(c *gin.Context) bool {
	if c == nil {
		return false
	}
	value, ok := c.Get(openAIResponsesSSEKeepaliveKey)
	if !ok {
		return false
	}
	k, ok := value.(*openAIResponsesSSEKeepalive)
	if !ok || k == nil {
		return false
	}
	k.mu.Lock()
	k.markStoppedLocked()
	// 当前实例未心跳时，前一次尝试（或外层）的心跳器可能已把响应头提交为 200。
	committed := k.started || k.accounting.load() > 0
	k.mu.Unlock()
	return committed
}

// OpenAICompactKeepaliveAdjustedWrittenSize 返回排除 compact 心跳注释字节后
// 的响应已写字节数；无心跳的请求等价于 c.Writer.Size()。心跳字节不构成语义
// 响应——handler 以"Forward 前后 Size 是否变化"判定是否已向客户端写出响应
// （变化则放弃 failover 换号），该判定不得被心跳污染，否则 compact 请求
// 一旦在上游等待期间发过心跳，上游 429/5xx 就不再换号（#3887 加固审计）。
// 仅心跳字节时归一化为 -1（gin 的"未写出"哨兵值），与提交前的快照可比。
func OpenAICompactKeepaliveAdjustedWrittenSize(c *gin.Context) int {
	return OpenAIResponsesKeepaliveAdjustedWrittenSize(c)
}

// OpenAIResponsesKeepaliveAdjustedWrittenSize 返回排除 Responses 心跳注释后的
// 业务响应字节数，用于 failover 与首业务输出判定。
func OpenAIResponsesKeepaliveAdjustedWrittenSize(c *gin.Context) int {
	if c == nil || c.Writer == nil {
		return -1
	}
	streamKeepaliveBytes := 0
	if value, ok := c.Get(openAIStreamKeepaliveBytesKey); ok {
		streamKeepaliveBytes, _ = value.(int)
	}
	size := c.Writer.Size()
	compactKeepaliveBytes := 0
	if value, ok := c.Get(openAICompactSSEKeepaliveKey); ok {
		if k, valid := value.(*openAICompactSSEKeepalive); valid && k != nil {
			k.mu.Lock()
			size = k.writer.Size()
			compactKeepaliveBytes = k.accounting.load()
			k.mu.Unlock()
		}
	}
	if size < 0 {
		return size
	}
	keepaliveBytes := compactKeepaliveBytes + streamKeepaliveBytes
	if keepaliveBytes <= 0 {
		return size
	}
	if real := size - keepaliveBytes; real > 0 {
		return real
	}
	return -1
}

type openAIResponsesSSEKeepaliveOwner struct {
	k *openAIResponsesSSEKeepalive
}

// takeOverOpenAIResponsesSSEKeepalive 停止后台心跳 goroutine，并将写入所有权
// 交给流式事件循环。此后心跳与业务事件由同一 goroutine 串行写出。
func takeOverOpenAIResponsesSSEKeepalive(c *gin.Context) (*openAIResponsesSSEKeepaliveOwner, bool, time.Time, time.Duration) {
	if c == nil {
		return nil, false, time.Time{}, 0
	}
	value, ok := c.Get(openAIResponsesSSEKeepaliveKey)
	if !ok {
		return nil, false, time.Time{}, 0
	}
	k, ok := value.(*openAIResponsesSSEKeepalive)
	if !ok || k == nil {
		return nil, false, time.Time{}, 0
	}
	k.mu.Lock()
	k.markStoppedLocked()
	committed := k.started
	lastWriteAt := k.lastWriteAt
	interval := k.interval
	k.mu.Unlock()
	if current, ok := c.Writer.(*openAIResponsesKeepaliveWriter); ok && current.k == k {
		c.Writer = k.writer
	}
	return &openAIResponsesSSEKeepaliveOwner{k: k}, committed, lastWriteAt, interval
}

func (o *openAIResponsesSSEKeepaliveOwner) beat() bool {
	if o == nil || o.k == nil {
		return false
	}
	o.k.mu.Lock()
	defer o.k.mu.Unlock()
	return o.k.writeBeatLocked()
}

func (o *openAIResponsesSSEKeepaliveOwner) committed() bool {
	if o == nil || o.k == nil {
		return false
	}
	o.k.mu.Lock()
	defer o.k.mu.Unlock()
	return o.k.started
}

func openAICompactSSEKeepaliveAccountingFor(c *gin.Context) *openAICompactSSEKeepaliveAccounting {
	if value, ok := c.Get(openAICompactSSEKeepaliveAccountingKey); ok {
		if accounting, valid := value.(*openAICompactSSEKeepaliveAccounting); valid && accounting != nil {
			return accounting
		}
	}
	accounting := &openAICompactSSEKeepaliveAccounting{}
	c.Set(openAICompactSSEKeepaliveAccountingKey, accounting)
	return accounting
}

// openAICompactKeepaliveWriter 包装 gin.ResponseWriter：写侧方法先停拍心跳
// （互斥锁下建立 happens-before），读侧方法仅加锁不停拍——热路径的状态读取
// （如 Forward 前的 Size 快照）不能误杀心跳。心跳 goroutine 直接写内层
// writer（k.writer），不经过本包装器，不会递归。
type openAIResponsesKeepaliveWriter struct {
	gin.ResponseWriter
	k *openAIResponsesSSEKeepalive
}

type openAICompactKeepaliveWriter = openAIResponsesKeepaliveWriter

// suspend 停拍心跳；幂等。任何响应构造（含 Header 访问——写响应必先操作
// 响应头）都视为请求侧接管 ResponseWriter。
func (w *openAIResponsesKeepaliveWriter) suspend() {
	if w.k == nil {
		return
	}
	w.k.Stop()
}

func (w *openAIResponsesKeepaliveWriter) Header() http.Header {
	if w.ResponseWriter == nil {
		return http.Header{}
	}
	return w.ResponseWriter.Header()
}

func (w *openAIResponsesKeepaliveWriter) Write(data []byte) (int, error) {
	if w.k != nil && isOpenAIResponsesSSEComment(data) {
		return w.k.writeExternalComment(data)
	}
	w.suspend()
	if w.ResponseWriter == nil {
		return 0, nil
	}
	return w.ResponseWriter.Write(data)
}

func (w *openAIResponsesKeepaliveWriter) WriteString(s string) (int, error) {
	if w.k != nil && isOpenAIResponsesSSEComment([]byte(s)) {
		return w.k.writeExternalComment([]byte(s))
	}
	w.suspend()
	if w.ResponseWriter == nil {
		return 0, nil
	}
	return w.ResponseWriter.WriteString(s)
}

func (w *openAIResponsesKeepaliveWriter) WriteHeader(code int) {
	w.suspend()
	if w.ResponseWriter == nil {
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *openAIResponsesKeepaliveWriter) WriteHeaderNow() {
	w.suspend()
	if w.ResponseWriter == nil {
		return
	}
	w.ResponseWriter.WriteHeaderNow()
}

func (w *openAIResponsesKeepaliveWriter) Flush() {
	if w.k != nil {
		w.k.mu.Lock()
		if w.k.externalCommentPending {
			w.k.externalCommentPending = false
			w.k.writer.Flush()
			w.k.mu.Unlock()
			return
		}
		w.k.mu.Unlock()
	}
	w.suspend()
	if w.ResponseWriter == nil {
		return
	}
	w.ResponseWriter.Flush()
}

func isOpenAIResponsesSSEComment(data []byte) bool {
	return strings.HasPrefix(strings.TrimSpace(string(data)), ":")
}

func (w *openAIResponsesKeepaliveWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if w.ResponseWriter == nil {
		return nil, nil, errors.New("response writer released")
	}
	return w.ResponseWriter.Hijack()
}

func (w *openAIResponsesKeepaliveWriter) CloseNotify() <-chan bool {
	if w.ResponseWriter == nil {
		ch := make(chan bool)
		close(ch)
		return ch
	}
	return w.ResponseWriter.CloseNotify()
}

func (w *openAIResponsesKeepaliveWriter) Pusher() http.Pusher {
	if w.ResponseWriter == nil {
		return nil
	}
	return w.ResponseWriter.Pusher()
}

func (w *openAIResponsesKeepaliveWriter) Status() int {
	if w.k == nil || w.ResponseWriter == nil {
		return 0
	}
	w.k.mu.Lock()
	defer w.k.mu.Unlock()
	return w.ResponseWriter.Status()
}

func (w *openAIResponsesKeepaliveWriter) Size() int {
	if w.k == nil || w.ResponseWriter == nil {
		return 0
	}
	w.k.mu.Lock()
	defer w.k.mu.Unlock()
	return w.ResponseWriter.Size()
}

func (w *openAIResponsesKeepaliveWriter) Written() bool {
	if w.k == nil || w.ResponseWriter == nil {
		return false
	}
	w.k.mu.Lock()
	defer w.k.mu.Unlock()
	return w.ResponseWriter.Written()
}
