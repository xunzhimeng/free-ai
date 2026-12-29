package handler

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSubmitUsageRecordTaskCopiesRequestContext(t *testing.T) {
	subsite := &service.Subsite{ID: 42, Status: "active"}
	parent := context.WithValue(context.Background(), ctxkey.ClientRequestID, "client-request-123")
	parent = context.WithValue(parent, ctxkey.RequestID, "request-456")
	parent = service.WithSubsiteTenant(parent, subsite)

	var gotClientRequestID string
	var gotRequestID string
	var gotSubsite *service.Subsite
	h := &GatewayHandler{}
	h.submitUsageRecordTask(parent, func(ctx context.Context) {
		gotClientRequestID, _ = ctx.Value(ctxkey.ClientRequestID).(string)
		gotRequestID, _ = ctx.Value(ctxkey.RequestID).(string)
		gotSubsite, _ = service.SubsiteTenantFromContext(ctx)
	})

	require.Equal(t, "client-request-123", gotClientRequestID)
	require.Equal(t, "request-456", gotRequestID)
	require.Same(t, subsite, gotSubsite)
}

func TestOpenAISubmitUsageRecordTaskCopiesRequestContext(t *testing.T) {
	subsite := &service.Subsite{ID: 77, Status: "active"}
	parent := context.WithValue(context.Background(), ctxkey.ClientRequestID, "openai-client-request-123")
	parent = context.WithValue(parent, ctxkey.RequestID, "openai-request-456")
	parent = service.WithSubsiteTenant(parent, subsite)

	var gotClientRequestID string
	var gotRequestID string
	var gotSubsite *service.Subsite
	h := &OpenAIGatewayHandler{}
	h.submitUsageRecordTask(parent, func(ctx context.Context) {
		gotClientRequestID, _ = ctx.Value(ctxkey.ClientRequestID).(string)
		gotRequestID, _ = ctx.Value(ctxkey.RequestID).(string)
		gotSubsite, _ = service.SubsiteTenantFromContext(ctx)
	})

	require.Equal(t, "openai-client-request-123", gotClientRequestID)
	require.Equal(t, "openai-request-456", gotRequestID)
	require.Same(t, subsite, gotSubsite)
}
