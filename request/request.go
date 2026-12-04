package request

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/afret0/wheel/log"
	"github.com/afret0/wheel/tool"
)

type BaseRpl[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

const errBodySnippetMax = 512

var client = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          512,
		MaxIdleConnsPerHost:   128,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	},
}

func statusError(resp *http.Response, url string) error {
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, errBodySnippetMax+1))
	suffix := ""
	if len(snippet) > errBodySnippetMax {
		snippet = snippet[:errBodySnippetMax]
		suffix = "...(truncated)"
	}
	_ = resp.Body.Close()
	return fmt.Errorf("statusCode is %v, url: %s, body: %s%s", resp.StatusCode, url, snippet, suffix)
}

func Post(ctx context.Context, ret interface{}, url string, body interface{}, headers ...http.Header) error {
	lg := log.CtxLogger(ctx).WithField("url", url)
	start := time.Now()

	ctx, span := startClientSpan(ctx, "POST", url)

	opId := tool.ConvertOpId(tool.OpId(ctx))
	hd := make(http.Header)
	hd.Add("Content-Type", "application/json")
	hd.Add("opId", opId)
	tool.InjectCallerHeader(hd)

	// 必须在 client span 创建之后注入, 否则透传的是上层 span 而非本次调用
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(hd))

	mergeHeader(hd, headers)

	payloadJson, err := json.Marshal(body)
	if err != nil {
		endClientSpan(span, 0, err)
		return err
	}

	payload := bytes.NewReader(payloadJson)
	req, err := http.NewRequestWithContext(ctx, "POST", url, payload)
	if err != nil {
		endClientSpan(span, 0, err)
		return err
	}
	req.Header = hd
	resp, err := client.Do(req)
	if err != nil {
		endClientSpan(span, 0, err)
		return err
	}

	if resp.StatusCode != 200 {
		err = statusError(resp, url)
		endClientSpan(span, resp.StatusCode, err)
		return err
	}

	respBody, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		endClientSpan(span, resp.StatusCode, err)
		return err
	}

	lg.Infof("done, cost: %dms", time.Since(start).Milliseconds())

	err = json.Unmarshal(respBody, ret)
	if err != nil {
		endClientSpan(span, resp.StatusCode, err)
		return err
	}

	endClientSpan(span, resp.StatusCode, nil)

	return nil
}

// Deprecated
func MarshallUrlParams(url string, params map[string]string) string {
	l := make([]string, 0)
	for k, v := range params {
		s := fmt.Sprintf("%s=%s", k, v)
		l = append(l, s)
	}
	s := strings.Join(l, "&")
	return fmt.Sprintf("%s?%s", url, s)
}

func Get(ctx context.Context, ret interface{}, url string, headers ...http.Header) error {
	lg := log.CtxLogger(ctx).WithField("url", url)
	start := time.Now()

	ctx, span := startClientSpan(ctx, "GET", url)

	opId := tool.OpId(ctx)
	hd := make(http.Header)
	hd.Add("opId", opId)
	tool.InjectCallerHeader(hd)

	// 必须在 client span 创建之后注入, 否则透传的是上层 span 而非本次调用
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(hd))

	mergeHeader(hd, headers)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		endClientSpan(span, 0, err)
		return err
	}
	req.Header = hd

	resp, err := client.Do(req)
	if err != nil {
		endClientSpan(span, 0, err)
		return err
	}

	if resp.StatusCode != 200 {
		err = statusError(resp, url)
		endClientSpan(span, resp.StatusCode, err)
		return err
	}

	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		endClientSpan(span, resp.StatusCode, err)
		return err
	}

	lg.Infof("done, cost: %dms", time.Since(start).Milliseconds())

	err = json.Unmarshal(body, ret)
	if err != nil {
		endClientSpan(span, resp.StatusCode, err)
		return err
	}

	endClientSpan(span, resp.StatusCode, nil)

	return nil
}
