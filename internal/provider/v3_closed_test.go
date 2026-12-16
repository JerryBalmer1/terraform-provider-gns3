package provider

import (
	"net/http"
	"testing"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// 3.0.6 answers 403 "The project is not opened" for every node, link, snapshot
// and drawing call on a closed project, node and link create included (2.2.61
// answered 409 for those two); docs/api-drift-v3.md, "Closed projects". The
// opener asks GET /projects/{id} after any of 403, 404 and 409.
func TestClosedCandidateOnV3Statuses(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict} {
		if !closedCandidate(&gns3.APIError{Method: "POST", Endpoint: "/v3/projects/p/nodes", StatusCode: status}) {
			t.Errorf("status %d is not a closed-project candidate", status)
		}
	}
	// A 422 (a malformed id) and a 500 are not about a closed project.
	for _, status := range []int{http.StatusUnprocessableEntity, http.StatusInternalServerError, http.StatusUnauthorized} {
		if closedCandidate(&gns3.APIError{StatusCode: status}) {
			t.Errorf("status %d must not be a closed-project candidate", status)
		}
	}
}
