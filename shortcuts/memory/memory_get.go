// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"context"
	"io"
	"strings"

	"code.byted.org/lark_search/larksuite-cli/errs"
	"code.byted.org/lark_search/larksuite-cli/internal/output"
	"code.byted.org/lark_search/larksuite-cli/shortcuts/common"
)

const getMemoryAPIPath = memoryAPIBasePath + "/get_memory"

// MemoryGet gets one Memory Hub entry by memory_key.
var MemoryGet = common.Shortcut{
	Service:     memoryService,
	Command:     "+get",
	Description: "Read a Memory Hub entry by key. Use work_map to list the user's projects, identify a task's project, or locate its source material.",
	Risk:        "read",
	Scopes:      []string{memoryScope},
	AuthTypes:   []string{"user"},
	HasFormat:   true,
	Tips: []string{
		"Example: lark-cli memory +get --memory-key personal_memory_snapshot --as user",
		"Example: lark-cli memory +get --memory-key work_map --sub-key projects/map-protocol --as user",
		"Tip: For work_map, read the root first. Repeat --sub-key to read up to 50 relevant subgraphs. If the user supplies a source link to summarize, open it directly.",
		"Tip: work_map defaults to " + workMapDefaultTTEnv + "; " + envMemoryTTEnv + " overrides the lane.",
		"Tip: --payload-mode defaults to full for other memory keys.",
	},
	Flags: []common.Flag{
		{Name: "memory-key", Desc: "Memory Hub memory_key", Required: true},
		{Name: "variant-key", Desc: "optional Memory Hub variant_key (defaults to " + workMapDefaultVariant + " for work_map)"},
		{Name: "payload-mode", Default: payloadModeFull, Desc: "payload mode (node for work_map)", Enum: []string{payloadModeMetadata, payloadModeSummary, payloadModeFull, payloadModeNode}},
		{Name: "sub-key", Type: "string_array", Desc: "work_map subgraph key (repeat for multiple subgraphs)"},
	},
	Validate: func(ctx context.Context, rctx *common.RuntimeContext) error {
		switch strings.TrimSpace(rctx.Str("memory-key")) {
		case "":
			return errs.NewValidationError(errs.SubtypeInvalidArgument, "--memory-key is required").WithParam("--memory-key")
		case workMapMemoryKey:
			return validateWorkMapGet(rctx)
		}
		if rctx.Changed("sub-key") {
			return errs.NewValidationError(errs.SubtypeInvalidArgument, "--sub-key requires --memory-key work_map").WithParam("--sub-key")
		}
		if rctx.Str("payload-mode") == payloadModeNode {
			return errs.NewValidationError(errs.SubtypeInvalidArgument, "--payload-mode must be metadata, summary, or full for this memory key").WithParam("--payload-mode")
		}
		return nil
	},
	DryRun: func(ctx context.Context, rctx *common.RuntimeContext) *common.DryRunAPI {
		plan := common.NewDryRunAPI().
			POST(getMemoryAPIPath).
			Desc("Get one Memory Hub entry").
			Body(buildGetMemoryBody(rctx))
		if strings.TrimSpace(rctx.Str("memory-key")) == workMapMemoryKey {
			plan.Set("headers", map[string]string{"X-Tt-Env": workMapHeaders().Get("X-Tt-Env")})
		}
		return plan
	},
	Execute: func(ctx context.Context, rctx *common.RuntimeContext) error {
		body := buildGetMemoryBody(rctx)
		if strings.TrimSpace(rctx.Str("memory-key")) == workMapMemoryKey {
			return getWorkMap(ctx, rctx, body, rctx.StrArray("sub-key"))
		}
		data, err := callMemoryAPITyped(rctx, "POST", getMemoryAPIPath, body)
		if err != nil {
			return err
		}
		out := unwrapMemoryData(data)
		rctx.OutFormat(out, nil, func(w io.Writer) {
			output.PrintTable(w, []map[string]interface{}{{
				"memory_key":   out["memory_key"],
				"variant_key":  out["variant_key"],
				"status":       out["status"],
				"payload_type": out["payload_type"],
				"detail_entry": out["detail_entry"],
			}})
		})
		return nil
	},
}

func buildGetMemoryBody(rctx *common.RuntimeContext) map[string]interface{} {
	body := map[string]interface{}{
		"memory_key":   strings.TrimSpace(rctx.Str("memory-key")),
		"payload_mode": strings.TrimSpace(rctx.Str("payload-mode")),
	}
	variantKey := strings.TrimSpace(rctx.Str("variant-key"))
	if body["memory_key"] == workMapMemoryKey {
		body["memory_key"] = workMapHubMemoryKey
		body["payload_mode"] = payloadModeNode
		if variantKey == "" {
			variantKey = workMapDefaultVariant
		}
		if subKeys := rctx.StrArray("sub-key"); len(subKeys) > 0 {
			body["sub_keys"] = subKeys
		}
	}
	if variantKey != "" {
		body["variant_key"] = variantKey
	}
	return body
}
