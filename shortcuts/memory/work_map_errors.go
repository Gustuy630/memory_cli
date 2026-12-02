// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package memory

import (
	"net/http"
	"strconv"
	"strings"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"

	"code.byted.org/lark_search/larksuite-cli/errs"
)

type workMapAPIError struct {
	Code              string `json:"code"`
	Message           string `json:"message"`
	RetryAfterSeconds int    `json:"retry_after_seconds"`
}

func (failure workMapAPIError) classify(cause error) error {
	message := strings.TrimSpace(failure.Message)
	if message == "" {
		message = "Work map request failed: " + failure.Code
	}
	var err error
	switch strings.ToUpper(failure.Code) {
	case "NOT_FOUND", "VARIANT_NOT_FOUND", "MAP_NOT_INITIALIZED", "NODE_NOT_FOUND", "SNAPSHOT_NOT_FOUND":
		err = errs.NewAPIError(errs.SubtypeNotFound, "%s", message).WithCause(cause)
	case "PERMISSION_DENIED":
		err = errs.NewPermissionError(errs.SubtypePermissionDenied, "%s", message).WithCause(cause)
	case "MAP_BUILDING":
		err = errs.NewAPIError(errs.SubtypeConflict, "%s", message).WithCause(cause).WithRetryable()
	case "MAP_CORRUPT", "INVALID_RESPONSE":
		err = errs.NewInternalError(errs.SubtypeInvalidResponse, "%s", message).WithCause(cause)
	case "INVALID_ARGUMENT":
		err = errs.NewValidationError(errs.SubtypeInvalidArgument, "%s", message).WithCause(cause)
	case "DEADLINE_EXCEEDED":
		err = errs.NewNetworkError(errs.SubtypeNetworkTimeout, "%s", message).WithCause(cause).WithRetryable()
	case "RATE_LIMITED", "TOO_MANY_REQUESTS":
		err = errs.NewAPIError(errs.SubtypeRateLimit, "%s", message).WithCause(cause).WithRetryable()
	case "PROVIDER_FAILED":
		err = errs.NewNetworkError(errs.SubtypeNetworkServer, "%s", message).WithCause(cause).WithRetryable()
	default:
		err = errs.NewAPIError(errs.SubtypeUnknown, "%s", message).WithCause(cause)
	}
	if problem, _ := errs.ProblemOf(err); problem.Retryable && failure.RetryAfterSeconds > 0 {
		problem.RetryAfterSeconds = failure.RetryAfterSeconds
	}
	return err
}

func workMapRequestError(memory workMapAPIData, response *larkcore.ApiResp, apiErr error) error {
	upstream, _ := errs.ProblemOf(apiErr)
	err := apiErr
	switch {
	case memory.Error != nil && memory.Error.Code != "":
		err = memory.Error.classify(apiErr)
	case memory.Status == "generating":
		building := workMapAPIError{Code: "MAP_BUILDING", Message: "Work map is being generated; try again later"}
		err = building.classify(apiErr)
	case apiErr != nil:
		code := workMapHTTPErrorCode(response.StatusCode)
		if code == "" && upstream != nil {
			code = workMapHTTPErrorCode(upstream.Code)
		}
		if code != "" {
			err = (workMapAPIError{Code: code, Message: apiErr.Error()}).classify(apiErr)
		}
	case memory.Error != nil:
		err = errs.NewInternalError(errs.SubtypeInvalidResponse, "Work map response contains an error without a code")
	}
	if problem, ok := errs.ProblemOf(err); ok {
		if upstream != nil && problem != upstream {
			problem.Code = upstream.Code
			problem.LogID = upstream.LogID
			problem.Hint = upstream.Hint
			problem.Troubleshooter = upstream.Troubleshooter
		}
		if problem.LogID == "" {
			problem.LogID = response.Header.Get("x-tt-logid")
		}
		if problem.Retryable && problem.RetryAfterSeconds == 0 {
			if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
				problem.RetryAfterSeconds = seconds
			}
		}
	}
	return err
}

func workMapHTTPErrorCode(code int) string {
	switch code {
	case http.StatusBadRequest:
		return "INVALID_ARGUMENT"
	case http.StatusForbidden:
		return "PERMISSION_DENIED"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusConflict:
		return "MAP_BUILDING"
	case http.StatusTooManyRequests:
		return "RATE_LIMITED"
	case http.StatusServiceUnavailable:
		return "PROVIDER_FAILED"
	case http.StatusGatewayTimeout:
		return "DEADLINE_EXCEEDED"
	default:
		return ""
	}
}
