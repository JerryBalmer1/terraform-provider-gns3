package provider

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
)

// unknownArgs lists the provider arguments that decide where or how the
// server is reached and are not known until apply. While any is unknown the
// provider does not contact the server.
func unknownArgs(m providerModel) []string {
	var out []string
	add := func(unknown bool, name string) {
		if unknown {
			out = append(out, name)
		}
	}
	add(m.Host.IsUnknown(), "host")
	add(m.Port.IsUnknown(), "port")
	add(m.Scheme.IsUnknown(), "scheme")
	add(m.Username.IsUnknown(), "username")
	add(m.Password.IsUnknown(), "password")
	add(m.Token.IsUnknown(), "token")
	add(m.InsecureSkipVerify.IsUnknown(), "insecure_skip_verify")
	return out
}

// describeAddress is the server address with where each part came from:
// the provider argument, its environment variable, or the default.
func describeAddress(cfg gns3.Config, m providerModel, getenv func(string) string) string {
	src := func(set bool, env string) string {
		switch {
		case set:
			return "argument"
		case env != "" && getenv(env) != "":
			return "environment variable " + env
		default:
			return "default"
		}
	}
	return fmt.Sprintf("%s (scheme from %s, host from %s, port from %s)", cfg.BaseURL(),
		src(!m.Scheme.IsNull(), ""),
		src(!m.Host.IsNull(), "GNS3_HOST"),
		src(!m.Port.IsNull(), "GNS3_PORT"))
}

// serverGate runs before every request except GET /v2/version. It checks the
// server version once, on the first request, and says which request was being
// attempted when the server cannot be reached. A failed check is not cached:
// the server may come up later in the same apply.
type serverGate struct {
	client  gns3.Client
	where   string
	unknown []string

	mu   sync.Mutex
	done bool
}

func (g *serverGate) check(ctx context.Context, method, endpoint string) error {
	if len(g.unknown) > 0 {
		return fmt.Errorf("cannot send %s %s: provider argument(s) %s are not known until apply, so the GNS3 server address is not known yet",
			method, endpoint, strings.Join(g.unknown, ", "))
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.done {
		return nil
	}
	v, err := g.client.GetVersion(ctx)
	if err != nil {
		return fmt.Errorf("cannot reach the GNS3 server at %s while attempting %s %s (checked with GET /v2/version, then GET /v3/version; "+
			"this provider release targets GNS3 2.2.x over v2, and 3.x over v3 for projects, templates, nodes, links, drawings, snapshots and the node actions): %w", g.where, method, endpoint, err)
	}
	g.done = true
	if !strings.HasPrefix(v.Version, "2.2.") && !strings.HasPrefix(v.Version, "3.") {
		// A diagnostic can only be raised by the call that holds the response,
		// and this runs below every resource, so the warning goes to the log.
		tflog.Warn(ctx, "Untested GNS3 server version", map[string]any{
			"address": g.where, "version": v.Version, "attempting": method + " " + endpoint,
			"note": "this provider release was built against GNS3 server 2.2.52 (API v2) and tested against 3.0.6 (API v3)",
		})
	}
	return nil
}
