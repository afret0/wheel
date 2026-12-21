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

func TestConvertOpIdSilentEvenWithEnableCaller(t *testing.T) {
	t.Setenv("HOSTNAME", "order-6d8f7b9c4d-x2abc")
	t.Setenv("ENABLE_CALLER", "true")

	var output bytes.Buffer
	lg := logrus.StandardLogger()
	originalOutput := lg.Out
	lg.SetOutput(&output)
	t.Cleanup(func() {
		lg.SetOutput(originalOutput)
	})

	GrpcCtx(context.Background())
	RenewCtx(context.Background())
	ConvertOpId("a")
	if strings.Contains(output.String(), "convert opId") {
		t.Fatalf("convert opId log should be deleted, got: %s", output.String())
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
