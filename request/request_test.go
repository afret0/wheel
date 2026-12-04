package request

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/afret0/wheel/log"
	"github.com/sirupsen/logrus"
)

type captureHook struct {
	mu      sync.Mutex
	entries []string
}

func (h *captureHook) Levels() []logrus.Level { return logrus.AllLevels }

func (h *captureHook) Fire(e *logrus.Entry) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = append(h.entries, e.Message)
	return nil
}

func (h *captureHook) all() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.entries...)
}

func TestNon200ErrorCarriesBodySnippet(t *testing.T) {
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":0,"message":"boom"}`))
	}))
	defer svr.Close()

	var rpl BaseRpl[int]
	err := Post(context.Background(), &rpl, svr.URL, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "statusCode is 500") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %q", err)
	}
}

func TestLargeErrorBodyTruncated(t *testing.T) {
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(strings.Repeat("x", 4096)))
	}))
	defer svr.Close()

	var rpl BaseRpl[int]
	err := Get(context.Background(), &rpl, svr.URL)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("err = %q", err)
	}
	if len(err.Error()) > 800 {
		t.Fatalf("err too long: %d", len(err.Error()))
	}
}

func TestSuccessLogsDoneWithoutBody(t *testing.T) {
	hook := &captureHook{}
	logger := log.GetLogger()
	logger.AddHook(hook)
	defer logger.ReplaceHooks(make(logrus.LevelHooks))

	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":1,"data":"respSecretMarker"}`))
	}))
	defer svr.Close()

	var rpl BaseRpl[string]
	if err := Post(context.Background(), &rpl, svr.URL, map[string]string{"uid": "reqSecretMarker"}); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if err := Get(context.Background(), &rpl, svr.URL); err != nil {
		t.Fatalf("Get: %v", err)
	}

	doneCount := 0
	for _, m := range hook.all() {
		if strings.Contains(m, "reqSecretMarker") || strings.Contains(m, "respSecretMarker") {
			t.Fatalf("body leaked into log: %q", m)
		}
		if strings.HasPrefix(m, "done, cost:") {
			doneCount++
		}
	}
	if doneCount != 2 {
		t.Fatalf("done lines = %d, want 2", doneCount)
	}
}
