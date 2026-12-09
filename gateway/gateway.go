package gateway

import (
	"context"
	"embed"
	"io/fs"
	"net/http"

	"github.com/codercollo/vaultline/gapi"
	"github.com/codercollo/vaultline/pb"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/encoding/protojson"
)

//go:embed swagger/*
var swaggerFS embed.FS

func NewHandler(ctx context.Context, grpcAddress string) (http.Handler, error) {
	jsonOption := runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
		MarshalOptions: protojson.MarshalOptions{
			UseProtoNames: true,
		},
		UnmarshalOptions: protojson.UnmarshalOptions{
			DiscardUnknown: true,
		},
	})

	grpcMux := runtime.NewServeMux(jsonOption)
	dialOpts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}

	if err := pb.RegisterVaultlineUserServiceHandlerFromEndpoint(ctx, grpcMux, grpcAddress, dialOpts); err != nil {
		return nil, err
	}
	if err := pb.RegisterVaultlineWalletServiceHandlerFromEndpoint(ctx, grpcMux, grpcAddress, dialOpts); err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/", grpcMux)

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	if subFS, err := fs.Sub(swaggerFS, "swagger"); err == nil {
		mux.Handle("/swagger/", http.StripPrefix("/swagger/", http.FileServer(http.FS(subFS))))
	}

	return gapi.HttpLogger(mux), nil
}
