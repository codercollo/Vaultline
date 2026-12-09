package gapi

import (
	"context"
	"net/http"
	"time"

	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func GrpcLogger(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	startTime := time.Now()
	result, err := handler(ctx, req)
	duration := time.Since(startTime)

	statusCode := codes.OK
	if st, ok := status.FromError(err); ok {
		statusCode = st.Code()
	}

	event := log.Info()
	if err != nil {
		event = log.Error().Err(err)
	}

	event.
		Str("protocol", "grpc").
		Str("method", info.FullMethod).
		Int("status_code", int(statusCode)).
		Str("status_text", statusCode.String()).
		Dur("duration", duration).
		Msg("handled gRPC request")

	return result, err
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
	numBytes   int
}

func (rec *statusRecorder) WriteHeader(code int) {
	rec.statusCode = code
	rec.ResponseWriter.WriteHeader(code)
}

func (rec *statusRecorder) Write(body []byte) (int, error) {
	n, err := rec.ResponseWriter.Write(body)
	rec.numBytes += n
	return n, err
}

func HttpLogger(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startTime := time.Now()
		rec := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		handler.ServeHTTP(rec, r)
		duration := time.Since(startTime)

		event := log.Info()
		if rec.statusCode >= 500 {
			event = log.Error()
		} else if rec.statusCode >= 400 {
			event = log.Warn()
		}

		event.
			Str("protocol", "http").
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Int("status_code", rec.statusCode).
			Str("status_text", http.StatusText(rec.statusCode)).
			Int("bytes", rec.numBytes).
			Dur("duration", duration).
			Msg("handled HTTP request")
	})
}
