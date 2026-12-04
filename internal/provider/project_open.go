package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// providerClient is what Configure hands to resources, data sources, actions
// and list resources: the API client plus the opener for closed projects. It
// embeds gns3.Client, so clientFrom and every existing call site keep working.
type providerClient struct {
	gns3.Client
	opener *projectOpener
}

// openerOf is the opener Configure attached to c; a client without one (a
// test double) never opens anything.
func openerOf(c gns3.Client) *projectOpener {
	if pc, ok := c.(*providerClient); ok {
		return pc.opener
	}
	return nil
}

// projectOpener opens a closed project when a node, link or action call needs
// it (provider argument open_closed_projects). 2.2.61 answers every
// single-node and single-link call on a closed project with 403 "The project
// is not opened", and POST .../open is idempotent, safe to send concurrently
// and starts the nodes of an auto_start project (docs/api-drift.md, "Closed
// projects (2.2.61)"). Calls are serialised per project, so a refresh of many
// nodes sends one open.
type projectOpener struct {
	client  gns3.Client
	enabled bool

	mu    sync.Mutex
	gates map[string]*projectGate
}

type projectGate struct {
	mu     sync.Mutex
	opened bool // this run opened the project
}

func newProjectOpener(c gns3.Client, enabled bool) *projectOpener {
	return &projectOpener{client: c, enabled: enabled, gates: map[string]*projectGate{}}
}

func (o *projectOpener) gate(projectID string) *projectGate {
	o.mu.Lock()
	defer o.mu.Unlock()
	g := o.gates[projectID]
	if g == nil {
		g = &projectGate{}
		o.gates[projectID] = g
	}
	return g
}

// closedProjectError is the error retry returns when a project is closed and
// the provider will not open it.
type closedProjectError struct{ msg string }

func (e *closedProjectError) Error() string { return e.msg }

// closedCandidate reports whether err could mean "the project is closed":
// 403 is what 2.2.61 answers; 404 and 409 are what other node and link
// endpoints and other servers have answered. GET /v2/projects/{id} decides.
func closedCandidate(err error) bool {
	var apiErr *gns3.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.StatusCode {
	case http.StatusForbidden, http.StatusNotFound, http.StatusConflict:
		return true
	}
	return false
}

// retry runs call. When it fails in a way that could mean the project is
// closed and open_closed_projects is true, it checks the project and, when it
// is closed with auto_start false, opens it (adding one warning to diags the
// first time) and runs call once more. In every other case it returns call's
// error unchanged. When the project is closed with auto_start true it returns
// a *closedProjectError that explains why nothing was opened. what names the
// object for messages, such as "node <id>".
func (o *projectOpener) retry(ctx context.Context, projectID, what string, diags *diag.Diagnostics, call func() error) error {
	err := call()
	if err == nil || o == nil || !o.enabled || !closedCandidate(err) {
		return err
	}
	reopened, oerr := o.openIfClosed(ctx, projectID, what, diags)
	if oerr != nil {
		return oerr
	}
	if !reopened {
		return err
	}
	return call()
}

// ensureOpen is for actions, which always need an open project: when
// open_closed_projects is true and the project is closed it opens it (same
// rules and warning as retry) before the action's first call. It returns an
// error only for the refusal (auto_start = true) or a failed open; in every
// other case the action carries on and its own calls report what they report.
func (o *projectOpener) ensureOpen(ctx context.Context, projectID, what string, diags *diag.Diagnostics) error {
	if o == nil || !o.enabled {
		return nil
	}
	_, err := o.openIfClosed(ctx, projectID, what, diags)
	return err
}

// openIfClosed reports true when the project is open and this run opened it
// (now or on an earlier call), false when it is open for another reason or
// does not exist (the caller's own error then stands).
func (o *projectOpener) openIfClosed(ctx context.Context, projectID, what string, diags *diag.Diagnostics) (bool, error) {
	g := o.gate(projectID)
	g.mu.Lock()
	defer g.mu.Unlock()

	p, err := o.client.GetProject(ctx, projectID)
	if gns3.IsNotFound(err) {
		return false, nil // the project is gone; the caller's error stands
	}
	if err != nil {
		return false, fmt.Errorf("could not check whether GNS3 project %s is closed (needed for %s): %w", projectID, what, err)
	}
	if p.Status != "closed" {
		return g.opened, nil
	}
	if p.AutoStart {
		return false, &closedProjectError{msg: fmt.Sprintf(
			"GNS3 project %q (%s) is closed, so %s could not be reached, and the provider did not open it: "+
				"the project has auto_start = true, and opening it would start all of its nodes. "+
				"A plan must not boot a lab. Either open the project yourself (in GNS3, or POST /v2/projects/%s/open) and run again, "+
				"or set auto_start = false on the gns3_project (apply it with -target, since a refresh of the nodes fails first) "+
				"and run again, when the provider will open the project itself. "+
				"The provider argument open_closed_projects = false turns this behaviour off.",
			p.Name, projectID, what, projectID)}
	}
	if _, err := o.client.OpenProject(ctx, projectID); err != nil {
		return false, fmt.Errorf("GNS3 project %q (%s) is closed and opening it for %s failed: %w", p.Name, projectID, what, err)
	}
	if !g.opened {
		g.opened = true
		diags.AddWarning(fmt.Sprintf("Opened closed GNS3 project %s", p.Name),
			fmt.Sprintf("GNS3 project %q (%s) was closed, so the provider opened it (POST /v2/projects/%s/open) to reach %s. "+
				"Its nodes were not started (auto_start is false). Set open_closed_projects = false on the provider to stop this.",
				p.Name, projectID, projectID, what))
	}
	return true, nil
}
