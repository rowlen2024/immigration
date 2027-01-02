package assistant

import (
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
)

func TestCorrectionWindow(t *testing.T) {
	var w correctionWindow
	for range 4 {
		if !w.acquire(time.Now()) {
			t.Fatal("提前阻塞")
		}
	}
	if w.acquire(time.Now()) {
		t.Fatal("第 5 个请求不应进入上游")
	}
	w.release(nil)
	if !w.acquire(time.Now()) {
		t.Fatal("释放后没有恢复")
	}
	w.release(aigateway.ErrBusy)
	if w.acquire(time.Now()) {
		t.Fatal("限流后立即重发")
	}
	if !w.acquire(time.Now().Add(11 * time.Second)) {
		t.Fatal("限流后没有恢复")
	}
}
