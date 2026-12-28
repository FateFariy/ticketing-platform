// Package sse 提供 Server-Sent Events 帧编码
package sse

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// Encoder 将事件编码为 SSE 帧并写入 HTTP 响应流
type Encoder struct {
	w           http.ResponseWriter
	flusher     http.Flusher
	mu          sync.Mutex
	lastWriteAt time.Time
	started     bool
}

// NewEncoder 构造编码器；响应写入器不支持 http.Flusher 时返回 ErrStreamUnsupported
func NewEncoder(w http.ResponseWriter) (*Encoder, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, errorx.ErrStreamUnsupported
	}
	return &Encoder{w: w, flusher: flusher}, nil
}

// Started 是否已写入任何字节（帧或注释行）
func (e *Encoder) Started() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.started
}

// LastWriteAt 最近一次成功写入的时间，用于空闲心跳判定
func (e *Encoder) LastWriteAt() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastWriteAt
}

// WriteJSON 序列化载荷并写成帧；序列化失败时不写入任何字节
func (e *Encoder) WriteJSON(payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化 SSE 事件: %w", err)
	}
	return e.WriteFrame(data)
}

// WriteFrame 写 "data: <data>\n\n"
func (e *Encoder) WriteFrame(data []byte) error {
	frame := make([]byte, 0, len(data)+8)
	frame = append(frame, "data: "...)
	frame = append(frame, data...)
	frame = append(frame, "\n\n"...)
	return e.write(frame)
}

// WriteComment 写注释行 ": <text>\n\n"，用于空闲心跳
func (e *Encoder) WriteComment(text string) error {
	return e.write([]byte(": " + text + "\n\n"))
}

// write 在锁内完成整帧写入并刷新，成功后更新写入状态
func (e *Encoder) write(frame []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, err := e.w.Write(frame); err != nil {
		return fmt.Errorf("写入 SSE 帧: %w", err)
	}
	e.flusher.Flush()
	e.started = true
	e.lastWriteAt = time.Now()
	return nil
}
