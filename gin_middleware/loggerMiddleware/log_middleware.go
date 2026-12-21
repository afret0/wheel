package loggerMiddleware

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/afret0/wheel/tool"
	"github.com/afret0/wheel/tool/recoverTool"
)

var middleWareLogger *logrus.Logger

func GetMiddleWareLogger() *logrus.Logger {
	if middleWareLogger != nil {
		return middleWareLogger
	}
	middleWareLogger = logrus.New()
	middleWareLogger.SetLevel(logrus.InfoLevel)
	middleWareLogger.SetReportCaller(false)

	middleWareLogger.SetFormatter(&logrus.JSONFormatter{PrettyPrint: false, TimestampFormat: "2006-01-02 15:04:05"})
	return middleWareLogger
}

type bodyLogWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w bodyLogWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

type Option struct {
	Service   string   `json:"service"`
	WhiteList []string `json:"whiteList"`
	//Deprecated
	ReportToSentry bool `json:"reportToSentry"`
	//Deprecated
	ReportToEmail bool `json:"reportToEmail"`
	//Deprecated
	RePanic bool `json:"rePanic"`

	EmailReceiver []string             `json:"emailReceiver"`
	EmailSvc      recoverTool.EmailSvc `json:"emailSvc"`
}

func panicMarshal(occurred any, stackTrace, opId string) string {
	s := fmt.Sprintf("Panic occurred: %s,\nopId: %s,\nstackTrace:\n %s", occurred, opId, stackTrace)
	return s
}

func LoggerMiddleware(opts ...*Option) gin.HandlerFunc {
	opt := new(Option)
	if len(opts) > 0 && opts[0] != nil {
		opt = opts[0]
	}

	return func(c *gin.Context) {
		opId := c.GetHeader("opId")
		if opId == "" {
			opId = strings.ReplaceAll(uuid.New().String(), "-", "")
		}

		app := c.GetHeader("app")
		if app == "" {
			app = "keke"
		}

		caller := c.GetHeader(tool.MetaCaller)

		c.Set("opId", opId)
		c.Request.Header.Set("opId", opId)

		startT := time.Now()
		req, _ := c.GetRawData()
		c.Request.Body = io.NopCloser(bytes.NewBuffer(req))
		blw := &bodyLogWriter{body: bytes.NewBufferString(""), ResponseWriter: c.Writer}
		c.Writer = blw
		reqUri := c.Request.RequestURI
		//token := c.GetHeader("token")

		clientIP := c.ClientIP()

		lg := GetMiddleWareLogger().WithFields(logrus.Fields{
			"type":   "middlewareLog",
			"uri":    reqUri,
			"domain": c.Request.Host,
			//"token":    token,
			"req":      string(req),
			"opId":     opId,
			"clientIP": clientIP,
			"reqTime":  startT.Format("2006-01-02 15:04:05"),
			"app":      app,
			"method":   c.Request.Method,
		})

		for _, uri := range opt.WhiteList {
			if strings.Contains(reqUri, uri) {
				return
			}
		}

		defer func() {

			if r := recover(); r != nil {
				stackTrace := recoverTool.FormatStack(string(debug.Stack()))

				p := panicMarshal(r, stackTrace, opId)

				panicFields := logrus.Fields{
					"panic": r,
					"stack": stackTrace,
					"opId":  opId,
				}
				if tool.EnvEnabled("ENABLE_CALLER") {
					panicFields["caller"] = caller
				}

				// 记录panic信息
				lg.WithFields(panicFields).Error(r)

				//opt.ReportToSentry = false
				//if tool.EnvEnabled("ENABLE_REPORT_TO_SENTRY") {
				//	//}
				//	//if opt.ReportToSentry {
				//	go sentry.CaptureException(fmt.Errorf("%s", p))
				//}

				if tool.EnvEnabled("ENABLE_REPORT_TO_EMAIL") {
					//if opt.ReportToEmail {
					go recoverTool.GetRecoverTool(&recoverTool.Option{
						Service:       opt.Service,
						Env:           tool.GetEnv(),
						EmailReceiver: opt.EmailReceiver,
						EmailSvc:      opt.EmailSvc,
					}).HandleRecover(r, stackTrace)
				}

				//if opt.RePanic {
				if tool.EnvEnabled("ENABLE_REPANIC") {
					panic(p)
				}

				err := status.Errorf(codes.Internal, "Panic occurred: %#v, stack: %s", r, stackTrace)
				// 设置500状态码
				//c.AbortWithStatus(http.StatusInternalServerError)
				c.JSON(http.StatusInternalServerError, gin.H{"code": 0, "message": err.Error()})
				return
			}

		}()

		c.Next()
		endT := time.Now()
		latencyT := endT.Sub(startT)
		statusCode := c.Writer.Status()
		uid := c.Request.Header.Get("_uid")

		if tool.EnvEnabled("ENABLE_CALLER") {
			lg = lg.WithFields(logrus.Fields{"caller": caller, "latency": latencyT.Milliseconds()})
		}

		fields := logrus.Fields{
			"uid":        uid,
			"statusCode": statusCode,
		}

		if statusCode >= 400 || tool.EnvEnabled("ENABLE_RES_LOG") {
			fields["res"] = blw.body.String()
		}

		switch {
		case statusCode >= 500:
			lg.WithFields(fields).Error("request log")
		case statusCode >= 400:
			lg.WithFields(fields).Warn("request log")
		default:
			lg.WithFields(fields).Info("request log")
		}
	}
}
