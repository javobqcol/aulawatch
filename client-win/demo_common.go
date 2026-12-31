// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"net/url"
	"strings"
)

func buildDemoViewerURL(serverURL string, d *DemoDirective) string {
	if d == nil || !d.Active {
		return ""
	}
	base := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	stream := strings.TrimSpace(d.Stream)
	token := strings.TrimSpace(d.ViewToken)
	if base == "" || stream == "" || token == "" {
		return ""
	}
	q := url.Values{}
	q.Set("stream", stream)
	q.Set("token", token)
	if by := strings.TrimSpace(d.StartedBy); by != "" {
		q.Set("by", by)
	}
	return base + "/demo-viewer.html?" + q.Encode()
}
