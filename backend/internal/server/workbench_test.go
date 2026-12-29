package server_test

import (
	"context"
	"testing"
	"time"

	"stds/backend/internal/leasing/application"
)

type sampleLeases struct{ parties contractParties }

func (sampleLeases) ListWorkbenchRows(context.Context, application.WorkbenchFilter, time.Time) (application.WorkbenchPage, error) {
	return application.WorkbenchPage{}, nil
}

func TestLEASE_038_InvalidWorkbenchView(t *testing.T) {
	s := newContractServer(t)
	req, rec := s.send(contractRequest{method: "GET", path: "/workbench-rows?view=unknown", actor: asStaff})
	loadContract(t).validate(t, req, rec)
	if rec.Code != 422 || decodeProblem(t, rec).Code != "platform.invalid_request" {
		t.Errorf("got %d %s, want invalid view", rec.Code, rec.Body)
	}
}
