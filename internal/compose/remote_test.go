package compose

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/rewdy/docker-dude/internal/runner"
)

func remoteFake(ref string, r runner.Result) *runner.Fake {
	return &runner.Fake{Results: map[string]runner.Result{
		"buildx imagetools inspect " + ref + " --format {{json .Manifest}}": r,
	}}
}

func pulled(ref string, digests ...string) ServiceImage {
	return ServiceImage{Service: "s", Ref: ref, Digests: digests, Platform: Platform{"linux", "arm64", "v8"}}
}

const (
	busyboxLatestIndex = "sha256:a46257e06c82ad85242d0d38077d0a52d9896389ca60a1a59d3463db586e5fa4"
	busybox136Index    = "sha256:73aaf090f3d85aa34ee199857f03fa3a95c8ede2ffd4cc2cdb5b94e566b11662"
	busyboxArm64       = "sha256:365a051f12e05767b598e643676f14a450fb678a75ccf2beb0052c95d5c73b83"
)

func TestCheckUpstreamCurrentByIndexDigest(t *testing.T) {
	f := remoteFake("busybox:latest", runner.Result{Stdout: string(fixture(t, "bx_manifest_index.json"))})
	got := CheckUpstream(context.Background(), f, pulled("busybox:latest", busyboxLatestIndex))
	if got.State != UpstreamCurrent || got.Remote != busyboxLatestIndex {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckUpstreamPinnedTagCurrent(t *testing.T) {
	f := remoteFake("busybox:1.36", runner.Result{Stdout: string(fixture(t, "bx_manifest_136.json"))})
	if got := CheckUpstream(context.Background(), f, pulled("busybox:1.36", busybox136Index)); got.State != UpstreamCurrent {
		t.Fatalf("a pinned old tag that is unchanged upstream is current: %+v", got)
	}
}

func TestCheckUpstreamCurrentByPlatformDigest(t *testing.T) {
	// A single-platform pull records the platform manifest digest, not the index.
	f := remoteFake("busybox:latest", runner.Result{Stdout: string(fixture(t, "bx_manifest_index.json"))})
	if got := CheckUpstream(context.Background(), f, pulled("busybox:latest", busyboxArm64)); got.State != UpstreamCurrent {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckUpstreamNewer(t *testing.T) {
	old := "sha256:" + "1111111111111111111111111111111111111111111111111111111111111111"
	f := remoteFake("busybox:latest", runner.Result{Stdout: string(fixture(t, "bx_manifest_index.json"))})
	got := CheckUpstream(context.Background(), f, pulled("busybox:latest", old))
	if got.State != UpstreamNewer || got.Remote != busyboxLatestIndex || got.Reason != ReasonNone {
		t.Fatalf("got %+v", got)
	}
}

// A digest that matches a different platform must not count as current.
func TestCheckUpstreamOtherPlatformDigestIsNotCurrent(t *testing.T) {
	data := fixture(t, "bx_manifest_index.json")
	amd64 := firstDigestFor(t, data, "amd64")
	f := remoteFake("busybox:latest", runner.Result{Stdout: string(data)})
	if got := CheckUpstream(context.Background(), f, pulled("busybox:latest", amd64)); got.State != UpstreamNewer {
		t.Fatalf("an amd64 digest on an arm64 image is not current: %+v", got)
	}
}

func firstDigestFor(t *testing.T, data []byte, arch string) string {
	t.Helper()
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Manifests {
		if e.Platform.Arch == arch {
			return e.Digest
		}
	}
	t.Fatalf("no %s entry", arch)
	return ""
}

func TestCheckUpstreamSinglePlatformManifest(t *testing.T) {
	single := `{"digest":"sha256:` + "aa" + `","mediaType":"application/vnd.oci.image.manifest.v1+json"}`
	f := remoteFake("app:1", runner.Result{Stdout: single})
	if got := CheckUpstream(context.Background(), f, pulled("app:1", "sha256:aa")); got.State != UpstreamCurrent {
		t.Fatalf("no index: compare the manifest digest directly: %+v", got)
	}
	if got := CheckUpstream(context.Background(), f, pulled("app:1", "sha256:bb")); got.State != UpstreamNewer {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckUpstreamUnknownReasons(t *testing.T) {
	cases := []struct {
		name string
		res  runner.Result
		want Reason
	}{
		{"tag not found", runner.Result{ExitCode: 1, Err: errString("x"), Stderr: string(fixture(t, "bx_notfound.txt"))}, ReasonNotFound},
		{"no such host", runner.Result{ExitCode: 1, Err: errString("x"), Stderr: string(fixture(t, "bx_nohost.txt"))}, ReasonUnreachable},
		{"auth", runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "ERROR: unauthorized: authentication required"}, ReasonAuth},
		{"denied", runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "denied: requested access to the resource is denied"}, ReasonAuth},
		{"no buildx", runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "docker: unknown command: docker buildx"}, ReasonNoBuildx},
		{"manifest unknown", runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "manifest unknown"}, ReasonNotFound},
		{"weird", runner.Result{ExitCode: 1, Err: errString("x"), Stderr: "something exploded"}, ReasonOther},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := remoteFake("busybox:latest", c.res)
			got := CheckUpstream(context.Background(), f, pulled("busybox:latest", busyboxLatestIndex))
			if got.State != UpstreamUnknown || got.Reason != c.want {
				t.Fatalf("got %+v want reason %v", got, c.want)
			}
			if c.want != ReasonOther && c.want.String() == "" {
				t.Fatal("every reason needs wording")
			}
		})
	}
}

func TestCheckUpstreamTimeoutIsUnreachable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := remoteFake("busybox:latest", runner.Result{ExitCode: -1, Err: errString("signal: killed")})
	if got := CheckUpstream(ctx, f, pulled("busybox:latest", busyboxLatestIndex)); got.Reason != ReasonUnreachable {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckUpstreamGarbageAnswerIsUnknown(t *testing.T) {
	for _, out := range []string{"", "not json", `{"mediaType":"x"}`} {
		f := remoteFake("busybox:latest", runner.Result{Stdout: out})
		if got := CheckUpstream(context.Background(), f, pulled("busybox:latest", busyboxLatestIndex)); got.State != UpstreamUnknown {
			t.Fatalf("%q: got %+v", out, got)
		}
	}
}

func TestCheckUpstreamSkipsWhatItCannotCompare(t *testing.T) {
	f := &runner.Fake{}
	cases := map[string]ServiceImage{
		"built":     {Ref: "app", Built: true, Digests: []string{"sha256:a"}},
		"no digest": {Ref: "app:1"},
		"no ref":    {Digests: []string{"sha256:a"}},
	}
	for name, si := range cases {
		got := CheckUpstream(context.Background(), f, si)
		if got.State != UpstreamUnknown || got.Reason != ReasonNoDigest {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if len(f.Calls) != 0 {
		t.Fatalf("nothing comparable: the registry must not be contacted: %v", f.Calls)
	}
}

// The check only ever reads: the argv must never contain a verb that changes state.
func TestCheckUpstreamIsReadOnly(t *testing.T) {
	f := remoteFake("busybox:latest", runner.Result{Stdout: string(fixture(t, "bx_manifest_index.json"))})
	CheckUpstream(context.Background(), f, pulled("busybox:latest", busyboxLatestIndex))
	argv := f.Calls[0]
	if argv[0] != "buildx" || argv[1] != "imagetools" || argv[2] != "inspect" {
		t.Fatalf("argv: %v", argv)
	}
	for _, a := range argv {
		switch a {
		case "pull", "push", "create", "rm", "prune", "tag":
			t.Fatalf("state-changing verb in %v", argv)
		}
	}
}

func TestPlatformMatches(t *testing.T) {
	p := Platform{"linux", "arm64", "v8"}
	cases := []struct {
		os, arch, variant string
		want              bool
	}{
		{"linux", "arm64", "v8", true},
		{"linux", "arm64", "", true}, // registry omits the variant
		{"linux", "arm64", "v7", false},
		{"linux", "amd64", "", false},
		{"windows", "arm64", "v8", false},
	}
	for _, c := range cases {
		if got := platformMatches(p, c.os, c.arch, c.variant); got != c.want {
			t.Errorf("%+v: got %v want %v", c, got, c.want)
		}
	}
	if !platformMatches(Platform{"linux", "arm64", ""}, "linux", "arm64", "v8") {
		t.Error("local image without variant matches any")
	}
}

func TestUpstreamStrings(t *testing.T) {
	if UpstreamCurrent.String() != "current" || UpstreamNewer.String() != "newer" || UpstreamUnknown.String() != "unknown" {
		t.Fatal("state strings")
	}
	for r := ReasonNotFound; r <= ReasonOther; r++ {
		if r.String() == "" {
			t.Errorf("reason %d has no wording", r)
		}
	}
}
