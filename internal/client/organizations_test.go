package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// WSO2 IS 7.3.0 can answer DELETE /organizations/{id} with 500 SE-50000 after the
// organization is already deleted: OrganizationCreationHandler's post-delete listener
// throws java.util.EmptyStackException when an application shared with the organization
// is deleted at the same time. Found 2026-12-21 in the weekly acceptance run
// (TestAccOrganization destroys the organizations and the shared application in parallel).
func newOrgDeleteServer(t *testing.T, deleteStatus int, orgRemains bool) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/api/server/v1/organizations/org-1") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(deleteStatus)
			if deleteStatus == http.StatusInternalServerError {
				_, _ = w.Write([]byte(`{"code":"SE-50000","message":"Unexpected Processing Error.","description":"Server encountered an error while serving the request."}`))
			}
		case http.MethodGet:
			if orgRemains {
				_, _ = w.Write([]byte(`{"id":"org-1","name":"x"}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"ORG-60064","message":"Invalid organization request.","description":"Organization can only be managed from an ancestor."}`))
		}
	}))
	t.Cleanup(srv.Close)
	c, err := New(Config{BaseURL: srv.URL, Username: "admin", Password: "admin", InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDeleteOrganization(t *testing.T) {
	ctx := context.Background()
	cases := map[string]struct {
		deleteStatus int
		orgRemains   bool
		wantErr      bool
	}{
		"Deleted":                {deleteStatus: http.StatusNoContent},
		"ServerErrorButDeleted":  {deleteStatus: http.StatusInternalServerError},
		"ServerErrorStillExists": {deleteStatus: http.StatusInternalServerError, orgRemains: true, wantErr: true},
		"BadRequestStillExists":  {deleteStatus: http.StatusBadRequest, orgRemains: true, wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := newOrgDeleteServer(t, tc.deleteStatus, tc.orgRemains)
			err := c.DeleteOrganization(ctx, "org-1")
			if (err != nil) != tc.wantErr {
				t.Errorf("DeleteOrganization() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
