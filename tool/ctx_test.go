package tool

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"golang.org/x/sync/errgroup"
)

func TestConvertOpIdLogGatedByEnableCaller(t *testing.T) {
	t.Setenv("HOSTNAME", "order-6d8f7b9c4d-x2abc")

	var output bytes.Buffer
	lg := logrus.StandardLogger()
	originalOutput := lg.Out
	lg.SetOutput(&output)
	t.Cleanup(func() {
		lg.SetOutput(originalOutput)
	})

	t.Setenv("ENABLE_CALLER", "false")
	GrpcCtx(context.Background())
	RenewCtx(context.Background())
	ConvertOpId("a")
	if strings.Contains(output.String(), "convert opId") {
		t.Fatalf("convert opId should be silent when ENABLE_CALLER off, got: %s", output.String())
	}

	output.Reset()
	t.Setenv("ENABLE_CALLER", "true")
	GrpcCtx(context.Background())
	RenewCtx(context.Background())
	ConvertOpId("a")
	if got := strings.Count(output.String(), "convert opId"); got != 3 {
		t.Fatalf("convert opId lines = %d, want 3", got)
	}
}

func Test_ctx(t *testing.T) {
	opId := "a"
	c := context.WithValue(NewCtxBK(), "opId", opId)
	fmt.Printf("opId: %s, caller: %s\n", opId, CallerInfo(0))

	RenewCtx(c)

	eg := errgroup.Group{}

	eg.Go(func() error {
		RenewCtx(c)
		return nil
	})

	eg.Go(func() error {
		func() {
			RenewCtx(c)
		}()

		return nil
	})

	eg.Wait()
}
