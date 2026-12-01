// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"code.byted.org/lark_search/larksuite-cli/internal/cmdutil"
	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
	"testing"
)

func TestLiveGraphCommandWindows(t *testing.T) {
	for _, cmd := range []common.Shortcut{liveGraphScan, liveGraphDetail, liveGraphNeighbors} {
		for _, tc := range []struct {
			flags []string
			valid bool
		}{
			{[]string{"--today"}, true}, {[]string{"--start-ms", "1796054400000", "--end-ms", "1796140800000"}, true}, {[]string{"--start-ms", "1796054400000"}, false}, {[]string{"--today", "--end-ms", "1796140800000"}, false},
		} {
			f, stdout, _, _ := cmdutil.TestFactory(t, memoryTestConfig(t))
			args := []string{cmd.Command, "--dry-run", "--as", "user"}
			if cmd.Command != liveGraphScan.Command {
				args = append(args, "--id", "node")
			}
			args = append(args, tc.flags...)
			err := runMemoryShortcut(t, cmd, args, f, stdout)
			if (err == nil) != tc.valid {
				t.Fatalf("%s %v: %v", cmd.Command, tc.flags, err)
			}
		}
	}
}

func TestLiveGraphDrainsOverlappingPages(t *testing.T) {
	row := map[string]any{"node_id": "n"}
	page := map[string]any{"nodes": []any{row}, "edges": []any{}, "cursor": "second", "has_more": true}
	body := map[string]any{"start_ms": int64(10)}
	got, err := collectLiveGraph(page, body, func() (map[string]any, error) {
		if body["cursor"] != "second" || body["start_ms"] != int64(10) {
			t.Fatal(body)
		}
		return map[string]any{"nodes": []any{row, map[string]any{"node_id": "m"}}, "edges": []any{map[string]any{"edge_id": "e"}}, "has_more": false}, nil
	})
	if err != nil || len(got["nodes"].([]any)) != 2 || len(got["edges"].([]any)) != 1 || got["has_more"] != false {
		t.Fatalf("%v: %v", got, err)
	}
	if _, err = collectLiveGraph(page, map[string]any{"cursor": "second"}, nil); err == nil {
		t.Fatal("expected repeated cursor error")
	}
}
