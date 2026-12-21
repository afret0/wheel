package loggerMiddleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func requestLogEntry(t *testing.T, status int, resEnabled string) map[string]any {
	t.Helper()
	t.Setenv("ENABLE_RES_LOG", resEnabled)
	gin.SetMode(gin.TestMode)

	var output bytes.Buffer
	logger := GetMiddleWareLogger()
	originalOutput := logger.Out
	logger.SetOutput(&output)
	t.Cleanup(func() {
		logger.SetOutput(originalOutput)
	})

	r := gin.New()
	r.Use(LoggerMiddleware())
	r.POST("/t", func(c *gin.Context) {
		c.String(status, "resBody")
	})

	svr := httptest.NewServer(r)
	t.Cleanup(svr.Close)

	resp, err := http.Post(svr.URL+"/t", "application/json", strings.NewReader(`{"uid":"u1"}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	_ = resp.Body.Close()

	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal log entry: %v, raw: %s", err, output.String())
	}
	return entry
}

func TestMiddlewareOmitsResponseByDefault(t *testing.T) {
	entry := requestLogEntry(t, http.StatusOK, "false")
	if _, ok := entry["res"]; ok {
		t.Fatal("res should not be logged by default")
	}
	if entry["req"] != `{"uid":"u1"}` {
		t.Fatalf("req = %v, want request body", entry["req"])
	}
}

func TestMiddlewareLogsResponseWhenEnabled(t *testing.T) {
	entry := requestLogEntry(t, http.StatusOK, "true")
	if entry["res"] != "resBody" {
		t.Fatalf("res = %v, want resBody", entry["res"])
	}
}

func TestMiddlewareKeepsResponseOnErrorStatus(t *testing.T) {
	entry := requestLogEntry(t, http.StatusInternalServerError, "false")
	if entry["res"] != "resBody" {
		t.Fatalf("res = %v, want resBody", entry["res"])
	}
	if entry["level"] != "error" {
		t.Fatalf("level = %v, want error", entry["level"])
	}
}
