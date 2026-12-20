package repository

import (
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestBuildOpsErrorLogsWhere_UnknownPlatformIncludesLegacyRows(t *testing.T) {
	where, args := buildOpsErrorLogsWhere(&service.OpsErrorLogFilter{Platform: "unknown"})
	if len(args) != 1 || args[0] != "unknown" || !strings.Contains(where, "(e.platform = $1 OR e.platform IS NULL OR e.platform = '')") {
		t.Fatalf("unexpected platform filter: %s, %v", where, args)
	}
}

func TestBuildOpsErrorLogsWhere_QueryUsesQualifiedColumns(t *testing.T) {
	filter := &service.OpsErrorLogFilter{
		Query: "ACCESS_DENIED",
	}

	where, args := buildOpsErrorLogsWhere(filter)
	if where == "" {
		t.Fatalf("where should not be empty")
	}
	if len(args) != 1 {
		t.Fatalf("args len = %d, want 1", len(args))
	}
	if !strings.Contains(where, "e.request_id ILIKE $") {
		t.Fatalf("where should include qualified request_id condition: %s", where)
	}
	if !strings.Contains(where, "e.client_request_id ILIKE $") {
		t.Fatalf("where should include qualified client_request_id condition: %s", where)
	}
	if !strings.Contains(where, "e.error_message ILIKE $") {
		t.Fatalf("where should include qualified error_message condition: %s", where)
	}
}

func TestBuildOpsErrorLogsWhere_UserQueryUsesExistsSubquery(t *testing.T) {
	filter := &service.OpsErrorLogFilter{
		UserQuery: "admin@",
	}

	where, args := buildOpsErrorLogsWhere(filter)
	if where == "" {
		t.Fatalf("where should not be empty")
	}
	if len(args) != 1 {
		t.Fatalf("args len = %d, want 1", len(args))
	}
	if !strings.Contains(where, "EXISTS (SELECT 1 FROM users u WHERE u.id = e.user_id AND u.email ILIKE $") {
		t.Fatalf("where should include EXISTS user email condition: %s", where)
	}
}

func TestBuildOpsErrorLogsWhere_MultiGroupUsesAny(t *testing.T) {
	where, args := buildOpsErrorLogsWhere(&service.OpsErrorLogFilter{
		GroupIDs: []int64{20, 10, 20},
	})
	if len(args) != 1 {
		t.Fatalf("args len = %d, want 1", len(args))
	}
	if !strings.Contains(where, "e.group_id = ANY($1)") {
		t.Fatalf("where should use ANY for multi-group filter: %s", where)
	}
}

func TestBuildDashboardWhere_MultiGroupUsesAny(t *testing.T) {
	start := time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC)
	end := start.Add(10 * time.Minute)
	filter := &service.OpsDashboardFilter{GroupIDs: []int64{11, 5, 11}}

	_, usageWhere, usageArgs, _ := buildUsageWhere(filter, start, end, 1)
	if len(usageArgs) != 3 || !strings.Contains(usageWhere, "ul.group_id = ANY($3)") {
		t.Fatalf("unexpected usage where: %s (args=%d)", usageWhere, len(usageArgs))
	}

	errWhere, errArgs, _ := buildErrorWhere(filter, start, end, 1)
	if len(errArgs) != 3 || !strings.Contains(errWhere, "group_id = ANY($3)") {
		t.Fatalf("unexpected error where: %s (args=%d)", errWhere, len(errArgs))
	}
}
