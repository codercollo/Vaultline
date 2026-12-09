package gapi

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/codercollo/vaultline/token"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const (
	authorizationHeaderKey  = "authorization"
	authorizationBearerType = "bearer"
	grpcGatewayUserAgentKey = "grpcgateway-user-agent"
	userAgentKey            = "user-agent"
	xForwardedForKey        = "x-forwarded-for"
)

type authPayloadContextKey struct{}

type ClientMetadata struct {
	UserAgent string
	ClientIP  string
}

func (server *Server) authorizeUser(ctx context.Context, allowedRoles ...string) (*token.Payload, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Errorf(codes.Unauthenticated, "missing metadata")
	}

	values := md.Get(authorizationHeaderKey)
	if len(values) == 0 {
		return nil, status.Errorf(codes.Unauthenticated, "missing authorization header")
	}

	fields := strings.Fields(values[0])
	if len(fields) < 2 {
		return nil, status.Errorf(codes.Unauthenticated, "invalid authorization header format")
	}

	authType := strings.ToLower(fields[0])
	if authType != authorizationBearerType {
		return nil, status.Errorf(codes.Unauthenticated, "unsupported authorization type %q", fields[0])
	}

	payload, err := server.tokenMaker.VerifyToken(fields[1])
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "invalid access token: %s", err)
	}

	if len(allowedRoles) > 0 {
		roleAllowed := false
		for _, r := range allowedRoles {
			if payload.Role == r {
				roleAllowed = true
				break
			}
		}
		if !roleAllowed {
			return nil, status.Errorf(codes.PermissionDenied, "permission denied for role %q", payload.Role)
		}
	}

	return payload, nil
}

func extractClientMetadata(ctx context.Context) ClientMetadata {
	meta := ClientMetadata{
		UserAgent: "",
		ClientIP:  "",
	}

	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if ua := md.Get(grpcGatewayUserAgentKey); len(ua) > 0 {
			meta.UserAgent = ua[0]
		} else if ua := md.Get(userAgentKey); len(ua) > 0 {
			meta.UserAgent = ua[0]
		}

		if xff := md.Get(xForwardedForKey); len(xff) > 0 {
			parts := strings.Split(xff[0], ",")
			meta.ClientIP = strings.TrimSpace(parts[0])
		}
	}

	if meta.ClientIP == "" {
		if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
			host, _, err := net.SplitHostPort(p.Addr.String())
			if err == nil {
				meta.ClientIP = host
			} else {
				meta.ClientIP = p.Addr.String()
			}
		}
	}

	return meta
}

func withAuthPayload(ctx context.Context, payload *token.Payload) context.Context {
	return context.WithValue(ctx, authPayloadContextKey{}, payload)
}

func authPayloadFromContext(ctx context.Context) (*token.Payload, bool) {
	p, ok := ctx.Value(authPayloadContextKey{}).(*token.Payload)
	return p, ok
}

func formatFieldError(field string, err error) string {
	return fmt.Sprintf("%s: %s", field, err.Error())
}
