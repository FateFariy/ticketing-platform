package sse

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// plainWriter 只实现 http.ResponseWriter，不实现 http.Flusher
type plainWriter struct {
	header http.Header
	body   bytes.Buffer
}

func (w *plainWriter) Header() http.Header { return w.header }

func (w *plainWriter) Write(p []byte) (int, error) { return w.body.Write(p) }

func (w *plainWriter) WriteHeader(int) {}

// unsupportedPayload 用于触发 json 序列化失败
type unsupportedPayload struct {
	Ch chan int `json:"ch"`
}

func TestWriteFrame(t *testing.T) {
	rec := httptest.NewRecorder()
	enc, err := NewEncoder(rec)
	if err != nil {
		t.Fatalf("构造编码器失败: %v", err)
	}

	if err := enc.WriteFrame([]byte(`{"ok":true}`)); err != nil {
		t.Fatalf("写帧失败: %v", err)
	}

	want := "data: {\"ok\":true}\n\n"
	if got := rec.Body.String(); got != want {
		t.Fatalf("帧文本不符，期望 %q，实际 %q", want, got)
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	enc, err := NewEncoder(rec)
	if err != nil {
		t.Fatalf("构造编码器失败: %v", err)
	}

	payload := struct {
		Text string `json:"text"`
	}{Text: "你好"}

	if err := enc.WriteJSON(payload); err != nil {
		t.Fatalf("写 JSON 帧失败: %v", err)
	}

	want := "data: {\"text\":\"你好\"}\n\n"
	if got := rec.Body.String(); got != want {
		t.Fatalf("帧文本不符，期望 %q，实际 %q", want, got)
	}
}

func TestWriteJSONMarshalErrorWritesNothing(t *testing.T) {
	rec := httptest.NewRecorder()
	enc, err := NewEncoder(rec)
	if err != nil {
		t.Fatalf("构造编码器失败: %v", err)
	}

	if err := enc.WriteJSON(unsupportedPayload{Ch: make(chan int)}); err == nil {
		t.Fatal("序列化失败时期望返回错误")
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("序列化失败时不应写入字节，实际写入 %q", rec.Body.String())
	}
	if enc.Started() {
		t.Fatal("序列化失败后 Started 应为 false")
	}
}

func TestWriteComment(t *testing.T) {
	rec := httptest.NewRecorder()
	enc, err := NewEncoder(rec)
	if err != nil {
		t.Fatalf("构造编码器失败: %v", err)
	}

	if err := enc.WriteComment("ping"); err != nil {
		t.Fatalf("写注释行失败: %v", err)
	}

	got := rec.Body.String()
	if got != ": ping\n\n" {
		t.Fatalf("注释行文本不符，实际 %q", got)
	}
	if strings.Contains(got, "event:") || strings.Contains(got, "data:") {
		t.Fatalf("注释行不应包含 event/data，实际 %q", got)
	}
}

func TestStartedAndLastWriteAt(t *testing.T) {
	rec := httptest.NewRecorder()
	enc, err := NewEncoder(rec)
	if err != nil {
		t.Fatalf("构造编码器失败: %v", err)
	}

	if enc.Started() {
		t.Fatal("初始 Started 应为 false")
	}
	if !enc.LastWriteAt().IsZero() {
		t.Fatalf("初始 LastWriteAt 应为零值，实际 %v", enc.LastWriteAt())
	}

	if err := enc.WriteComment("ping"); err != nil {
		t.Fatalf("写注释行失败: %v", err)
	}

	if !enc.Started() {
		t.Fatal("写入后 Started 应为 true")
	}
	if enc.LastWriteAt().IsZero() {
		t.Fatal("写入后 LastWriteAt 应为非零值")
	}
}

func TestNewEncoderUnsupportedFlusher(t *testing.T) {
	_, err := NewEncoder(&plainWriter{header: http.Header{}})
	if !errors.Is(err, errorx.ErrStreamUnsupported) {
		t.Fatalf("期望 ErrStreamUnsupported，实际 %v", err)
	}
}

func TestConcurrentWriteFrameNotInterleaved(t *testing.T) {
	rec := httptest.NewRecorder()
	enc, err := NewEncoder(rec)
	if err != nil {
		t.Fatalf("构造编码器失败: %v", err)
	}

	const workers = 8
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			if err := enc.WriteFrame([]byte(`{"n":1}`)); err != nil {
				t.Errorf("并发写帧失败: %v", err)
			}
		}()
	}
	wg.Wait()

	body := rec.Body.String()
	frames := strings.Split(strings.TrimSuffix(body, "\n\n"), "\n\n")
	if len(frames) != workers {
		t.Fatalf("期望 %d 帧，实际 %d", workers, len(frames))
	}
	if strings.Contains(body, "event:") {
		t.Fatalf("并发帧不应包含 event 行，实际 %q", body)
	}
	for _, frame := range frames {
		if frame != "data: {\"n\":1}" {
			t.Fatalf("帧被交错，实际 %q", frame)
		}
	}
}
