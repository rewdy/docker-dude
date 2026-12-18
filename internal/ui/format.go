package ui

import (
	"strings"

	"github.com/rewdy/docker-dude/internal/compose"
)

// shortImage drops registry host and namespaces: "reg:443/ns/nginx:alpine" -> "nginx:alpine".
func shortImage(image string) string {
	if i := strings.LastIndex(image, "/"); i >= 0 {
		image = image[i+1:]
	}
	if name, digest, ok := strings.Cut(image, "@sha256:"); ok {
		image = name + "@sha256:" + digest[:min(len(digest), 8)]
	}
	return image
}

// displayImage is the image column text. Locally built services say so.
func displayImage(c compose.Container) string {
	s := shortImage(c.Image)
	if c.Built {
		s += " (built)"
	}
	return s
}

// compactPorts turns docker's verbose port list into "6380>6379, 80".
// IPv4/IPv6 duplicates collapse; unpublished ports show as the bare port.
func compactPorts(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var out []string
	seen := map[string]bool{}
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var s string
		if left, right, ok := strings.Cut(part, "->"); ok {
			host := left
			if i := strings.LastIndex(left, ":"); i >= 0 {
				host = left[i+1:]
			}
			s = host + ">" + trimTCP(right)
		} else {
			s = trimTCP(part)
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

func trimTCP(p string) string { return strings.TrimSuffix(p, "/tcp") }

// window returns the slice [start,end) of n rows that fits in h rows and keeps sel visible.
func window(n, sel, h int) (start, end int) {
	if h <= 0 {
		return 0, 0
	}
	if n <= h {
		return 0, n
	}
	start = max(0, min(sel-h/2, n-h))
	return start, start + h
}
