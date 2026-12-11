// Package logging configures the process-wide structured logger used by every
// Lambda and CLI entrypoint.
//
// Output is JSON inside AWS Lambda (so CloudWatch Logs Insights can filter on
// fields) and human-readable text everywhere else. LOG_FORMAT and LOG_LEVEL
// override the defaults.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/lambdacontext"
)

const (
	// EnvLevel selects the minimum level: debug, info (default), warn, or error.
	EnvLevel = "LOG_LEVEL"
	// EnvFormat forces the output encoding: json or text. When unset, JSON is
	// used inside AWS Lambda and text otherwise.
	EnvFormat = "LOG_FORMAT"

	envLambdaFunction = "AWS_LAMBDA_FUNCTION_NAME"
)

// Init builds the logger for service from the process environment, installs it
// as the slog default (which also routes the standard library "log" package
// through it), and returns it.
func Init(service string) *slog.Logger {
	logger := New(os.Stderr, service, os.Getenv)
	slog.SetDefault(logger)
	return logger
}

// New builds a logger writing to w. getenv supplies LOG_FORMAT, LOG_LEVEL, and
// AWS_LAMBDA_FUNCTION_NAME so callers and tests do not touch the real
// environment.
func New(w io.Writer, service string, getenv func(string) string) *slog.Logger {
	level, levelErr := ParseLevel(getenv(EnvLevel))
	format, formatErr := selectFormat(getenv)
	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if format == "json" {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}
	logger := slog.New(handler).With("service", service)

	if levelErr != nil {
		logger.Warn("invalid log level; using info", "error", levelErr)
	}
	if formatErr != nil {
		logger.Warn("invalid log format; using default", "error", formatErr)
	}
	return logger
}

// ParseLevel converts a LOG_LEVEL value into a slog level. An empty value is
// info without error; an unrecognized value is info with an error.
func ParseLevel(value string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("unknown %s %q (want debug, info, warn, or error)", EnvLevel, value)
	}
}

// selectFormat returns "json" or "text". An invalid LOG_FORMAT is reported and
// ignored in favor of the environment default.
func selectFormat(getenv func(string) string) (string, error) {
	var err error
	switch value := strings.ToLower(strings.TrimSpace(getenv(EnvFormat))); value {
	case "json", "text":
		return value, nil
	case "":
	default:
		err = fmt.Errorf("unknown %s %q (want json or text)", EnvFormat, getenv(EnvFormat))
	}
	if getenv(envLambdaFunction) != "" {
		return "json", err
	}
	return "text", err
}

type contextKey struct{}

// WithLogger returns a context that carries logger.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, contextKey{}, logger)
}

// With returns a context whose logger has args (key/value pairs) attached to
// every record, starting from the logger already in ctx.
func With(ctx context.Context, args ...any) context.Context {
	return WithLogger(ctx, FromContext(ctx).With(args...))
}

// FromContext returns the logger stored in ctx, or slog.Default() when none is.
func FromContext(ctx context.Context) *slog.Logger {
	if ctx != nil {
		if logger, ok := ctx.Value(contextKey{}).(*slog.Logger); ok && logger != nil {
			return logger
		}
	}
	return slog.Default()
}

// LambdaRequestID returns the AWS Lambda invocation ID carried by ctx, or ""
// when ctx did not come from the Lambda runtime.
func LambdaRequestID(ctx context.Context) string {
	if lc, ok := lambdacontext.FromContext(ctx); ok {
		return lc.AwsRequestID
	}
	return ""
}

// WithInvocation attaches the Lambda invocation ID as request_id so every log
// line written during one invocation can be correlated. Outside Lambda it
// returns ctx unchanged.
func WithInvocation(ctx context.Context) context.Context {
	if id := LambdaRequestID(ctx); id != "" {
		return With(ctx, "request_id", id)
	}
	return ctx
}

// Fatal logs msg at error level and exits with status 1. It is meant for CLI
// and Lambda bootstrap failures only.
func Fatal(msg string, args ...any) {
	slog.Error(msg, args...)
	os.Exit(1)
}

// Logf adapts logger to the printf-style callbacks used by packages that take
// an injected log function. Records are emitted at level.
func Logf(logger *slog.Logger, level slog.Level) func(format string, args ...any) {
	return func(format string, args ...any) {
		logger.Log(context.Background(), level, fmt.Sprintf(format, args...))
	}
}
