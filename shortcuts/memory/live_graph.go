// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
)

func liveGraphShortcut(action string, flags ...common.Flag) common.Shortcut {
	path := memoryAPIBasePath + "/live_graph/" + action
	windowFlags := []common.Flag{
		{Name: "today", Type: "bool", Desc: "Use today's local calendar day"},
		{Name: "start-ms", Desc: "Inclusive Unix timestamp in milliseconds"},
		{Name: "end-ms", Desc: "Exclusive Unix timestamp in milliseconds"},
	}
	return common.Shortcut{
		Service:     memoryService,
		Command:     "+live-" + action,
		Description: "Query live graph " + action,
		Risk:        "read",
		AuthTypes:   []string{"user"},
		Scopes:      []string{memoryScope},
		HasFormat:   true,
		Flags:       append(windowFlags, flags...),
		Validate: func(_ context.Context, r *common.RuntimeContext) error {
			_, err := liveGraphBody(action, r, time.Now())
			return err
		},
		DryRun: func(_ context.Context, r *common.RuntimeContext) *common.DryRunAPI {
			body, _ := liveGraphBody(action, r, time.Now())
			return common.NewDryRunAPI().POST(path).Body(body)
		},
		Execute: func(ctx context.Context, r *common.RuntimeContext) error {
			body, err := liveGraphBody(action, r, time.Now())
			if err != nil {
				return err
			}
			call := func() (map[string]any, error) {
				resp, err := callMemoryAPITypedWithContext(r, ctx, "POST", path, body)
				if err != nil {
					return nil, err
				}
				if data, ok := resp["data"].(map[string]any); ok {
					return data, nil
				}
				return resp, nil
			}
			page, err := call()
			if err != nil {
				return err
			}
			if action != "detail" && !r.Changed("limit") {
				page, err = collectLiveGraph(page, body, call)
				if err != nil {
					return err
				}
			}
			r.OutFormat(page, nil, nil)
			return nil
		}}
}

var liveGraphScan = liveGraphShortcut("scan", common.Flag{Name: "sources", Type: "string_slice", Desc: "Comma-separated sources (default: all seven)"}, common.Flag{Name: "limit", Type: "int", Desc: "Request a single page with this per-source limit (1-100)"}, common.Flag{Name: "cursor", Desc: "Resume a scan with the same time window and page size"})
var liveGraphDetail = liveGraphShortcut("detail", common.Flag{Name: "id", Type: "string_array", Required: true, Desc: "Node or edge ID; repeat for multiple IDs"}, common.Flag{Name: "body", Type: "bool", Desc: "Include content"}, common.Flag{Name: "attachments", Type: "bool", Desc: "Include attachment details"})
var liveGraphNeighbors = liveGraphShortcut("neighbors", common.Flag{Name: "id", Required: true, Desc: "Seed node ID"}, common.Flag{Name: "cursor", Desc: "Resume from a neighbors cursor"})

func liveGraphBody(action string, r *common.RuntimeContext, now time.Time) (map[string]any, error) {
	b := map[string]any{}
	if r.Bool("today") {
		if r.Changed("start-ms") || r.Changed("end-ms") {
			return nil, common.ValidationErrorf("--today cannot be combined with --start-ms or --end-ms")
		}
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		b["start_ms"] = start.UnixMilli()
		b["end_ms"] = start.AddDate(0, 0, 1).UnixMilli()
	} else if action == "scan" || r.Changed("start-ms") || r.Changed("end-ms") {
		start, e1 := strconv.ParseInt(r.Str("start-ms"), 10, 64)
		end, e2 := strconv.ParseInt(r.Str("end-ms"), 10, 64)
		if e1 != nil || e2 != nil || start <= 0 || end <= start {
			return nil, common.ValidationErrorf("supply --today or a valid --start-ms and --end-ms pair")
		}
		b["start_ms"] = start
		b["end_ms"] = end
	}
	switch action {
	case "scan":
		if src := r.StrSlice("sources"); len(src) > 0 {
			b["sources"] = src
		}
		if r.Changed("limit") {
			v := r.Int("limit")
			if v < 1 || v > 100 {
				return nil, common.ValidationErrorf("--limit must be 1 to 100")
			}
			b["limit"] = v
		}
	case "detail":
		b["ids"] = r.StrArray("id")
		b["body"] = r.Bool("body")
		b["attachments"] = r.Bool("attachments")
	case "neighbors":
		b["id"] = r.Str("id")
	}
	if action != "detail" && r.Str("cursor") != "" {
		b["cursor"] = r.Str("cursor")
	}
	return b, nil
}

func collectLiveGraph(page, body map[string]any, next func() (map[string]any, error)) (map[string]any, error) {
	out := map[string]any{"has_more": false}
	statuses := map[string]any{}
	cursors := map[string]bool{}
	if initial, ok := body["cursor"].(string); ok {
		cursors[initial] = true
	}
	nodes, edges := []any{}, []any{}
	nodeIDs, edgeIDs := map[string]bool{}, map[string]bool{}
	for {
		var err error
		nodes, err = appendLiveRecords(nodes, nodeIDs, page, "nodes", "node_id")
		if err != nil {
			return nil, err
		}
		edges, err = appendLiveRecords(edges, edgeIDs, page, "edges", "edge_id")
		if err != nil {
			return nil, err
		}
		if s, ok := page["source_status"].(map[string]any); ok {
			for k, v := range s {
				statuses[k] = v
			}
		}
		more, ok := page["has_more"].(bool)
		if !ok {
			return nil, fmt.Errorf("live graph response is missing has_more")
		}
		if !more {
			break
		}
		cursor, _ := page["cursor"].(string)
		if cursor == "" || cursors[cursor] {
			return nil, fmt.Errorf("live graph pagination did not advance")
		}
		cursors[cursor] = true
		body["cursor"] = cursor
		page, err = next()
		if err != nil {
			return nil, err
		}
	}
	out["nodes"] = nodes
	out["edges"] = edges
	out["source_status"] = statuses
	return out, nil
}

func appendLiveRecords(dst []any, seen map[string]bool, page map[string]any, field, key string) ([]any, error) {
	values, ok := page[field].([]any)
	if !ok {
		return nil, fmt.Errorf("invalid %s in live graph response", field)
	}
	for _, v := range values {
		item, _ := v.(map[string]any)
		id, _ := item[key].(string)
		if id == "" {
			return nil, fmt.Errorf("missing %s in live graph response", key)
		}
		if !seen[id] {
			seen[id] = true
			dst = append(dst, item)
		}
	}
	return dst, nil
}
