package compose

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/rewdy/docker-dude/internal/runner"
)

// TestCheckUpstreamLive runs the check against the real docker CLI and registry.
// It reads only, but needs network, so it runs only when DD_E2E_NET=1.
func TestCheckUpstreamLive(t *testing.T) {
	if os.Getenv("DD_E2E_NET") == "" {
		t.Skip("set DD_E2E_NET=1 to run against real registries")
	}
	ex := runner.Docker{}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	for _, ref := range []string{"busybox:latest", "busybox:1.36"} {
		items, _, err := InspectImages(ctx, ex, []string{ref})
		if err != nil || len(items) == 0 {
			t.Skipf("%s not on disk: %v", ref, err)
		}
		it := items[normalizeRef(ref)]
		si := ServiceImage{Ref: ref, Digests: digestsOf(it.RepoDigests), Platform: Platform{it.OS, it.Arch, it.Variant}}
		got := CheckUpstream(ctx, ex, si)
		t.Logf("%s -> %s (reason %q)", ref, got.State, got.Reason)
		if got.State != UpstreamCurrent {
			t.Errorf("%s was pulled recently and unchanged upstream: %+v", ref, got)
		}
	}

	// Same image, but pretend the local copy is an older build: must read as newer.
	stale := ServiceImage{Ref: "busybox:latest", Digests: []string{"sha256:" + "0000000000000000000000000000000000000000000000000000000000000000"}, Platform: Platform{"linux", "arm64", "v8"}}
	if got := CheckUpstream(ctx, ex, stale); got.State != UpstreamNewer {
		t.Errorf("stale digest should be newer: %+v", got)
	}

	missing := ServiceImage{Ref: "busybox:no-such-tag-xyz", Digests: []string{"sha256:aa"}}
	if got := CheckUpstream(ctx, ex, missing); got.State != UpstreamUnknown || got.Reason != ReasonNotFound {
		t.Errorf("missing tag: %+v", got)
	}
	offline := ServiceImage{Ref: "registry.invalid.example/foo:latest", Digests: []string{"sha256:aa"}}
	if got := CheckUpstream(ctx, ex, offline); got.State != UpstreamUnknown || got.Reason != ReasonUnreachable {
		t.Errorf("bad host: %+v", got)
	}
}
