package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

// TestLoadConfig tests configuration loading from environment variables.
func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
		wantURL string
	}{
		{
			name: "valid config with JIRA_BASE_URL",
			env: map[string]string{
				"JIRA_API_TOKEN": "test-token",
				"JIRA_BASE_URL":  "https://example.atlassian.net",
			},
			wantErr: false,
			wantURL: "https://example.atlassian.net/rest",
		},
		{
			name: "valid config with JIRA_HOST",
			env: map[string]string{
				"JIRA_API_TOKEN": "test-token",
				"JIRA_HOST":      "example.atlassian.net",
			},
			wantErr: false,
			wantURL: "https://example.atlassian.net/rest",
		},
		{
			name: "missing token",
			env: map[string]string{
				"JIRA_BASE_URL": "https://example.atlassian.net",
			},
			wantErr: true,
		},
		{
			name: "missing URL",
			env: map[string]string{
				"JIRA_API_TOKEN": "test-token",
			},
			wantErr: true,
		},
		{
			name: "invalid URL format",
			env: map[string]string{
				"JIRA_API_TOKEN": "test-token",
				"JIRA_BASE_URL":  "://invalid-url",
			},
			wantErr: true,
		},
		{
			name: "invalid URL scheme",
			env: map[string]string{
				"JIRA_API_TOKEN": "test-token",
				"JIRA_BASE_URL":  "ftp://example.com",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			config, err := loadConfig()
			if (err != nil) != tt.wantErr {
				t.Errorf("loadConfig() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && config.BaseURL != tt.wantURL {
				t.Errorf("loadConfig() BaseURL = %v, want %v", config.BaseURL, tt.wantURL)
			}
		})
	}
}

// TestGetJSONBranches tests additional branches of getJSON function.
func TestGetJSONBranches(t *testing.T) {
	t.Run("API error branch", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error": "not found"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL,
			Token:   "test-token",
		})

		ctx := context.Background()
		var result map[string]any
		err := client.getJSON(ctx, "/test", url.Values{}, &result)

		if err == nil {
			t.Error("expected error for API error")
		} else if !strings.Contains(err.Error(), "API error (status 404)") {
			t.Errorf("expected API error message, got: %v", err)
		}
	})

	t.Run("invalid JSON response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{invalid json`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL,
			Token:   "test-token",
		})

		ctx := context.Background()
		var result map[string]any
		err := client.getJSON(ctx, "/test", url.Values{}, &result)

		if err == nil {
			t.Error("expected error for invalid JSON")
		} else if !strings.Contains(err.Error(), "failed to decode JSON") {
			t.Errorf("expected JSON decode error, got: %v", err)
		}
	})

	t.Run("successful JSON decoding", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"test": "success", "number": 42}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL,
			Token:   "test-token",
		})

		ctx := context.Background()
		var result map[string]any
		err := client.getJSON(ctx, "/test", url.Values{}, &result)

		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if result["test"] != "success" {
			t.Errorf("expected test field to be 'success', got %v", result["test"])
		}
		if result["number"] != float64(42) {
			t.Errorf("expected number field to be 42, got %v", result["number"])
		}
	})
}

// TestGetArguments tests extracting arguments from MCP requests.
func TestGetArguments(t *testing.T) {
	t.Run("nil arguments", func(t *testing.T) {
		req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: nil}}
		args, err := getArguments(req)
		if err != nil || len(args) != 0 {
			t.Errorf("expected empty args, got %v, %v", args, err)
		}
	})

	t.Run("invalid arguments type", func(t *testing.T) {
		req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: "not-a-map"}}
		_, err := getArguments(req)
		if err == nil {
			t.Error("expected error for non-map arguments")
		}
	})
}

// TestNewQueryWithCommonArgs tests mapping MCP arguments to URL query parameters.
func TestNewQueryWithCommonArgs(t *testing.T) {
	t.Run("with all parameters", func(t *testing.T) {
		args := map[string]any{
			"maxResults": float64(10),
			"startAt":    float64(5),
			"expand":     "names,schema",
		}
		query := newQueryWithCommonArgs(args)

		if query.Get("maxResults") != "10" {
			t.Errorf("expected maxResults 10, got %s", query.Get("maxResults"))
		}
		if query.Get("startAt") != "5" {
			t.Errorf("expected startAt 5, got %s", query.Get("startAt"))
		}
		if query.Get("expand") != "names,schema" {
			t.Errorf("expected expand names,schema, got %s", query.Get("expand"))
		}
	})

	t.Run("empty expand parameter", func(t *testing.T) {
		args := map[string]any{
			"maxResults": float64(20),
			"startAt":    float64(0),
			"expand":     "",
		}
		query := newQueryWithCommonArgs(args)

		if query.Get("maxResults") != "20" {
			t.Errorf("expected maxResults 20, got %s", query.Get("maxResults"))
		}
		if query.Get("startAt") != "0" {
			t.Errorf("expected startAt 0, got %s", query.Get("startAt"))
		}
		if query.Get("expand") != "" {
			t.Errorf("expected empty expand, got %s", query.Get("expand"))
		}
	})

	t.Run("non-string expand parameter", func(t *testing.T) {
		args := map[string]any{
			"maxResults": float64(5),
			"expand":     123,
		}
		query := newQueryWithCommonArgs(args)

		if query.Get("maxResults") != "5" {
			t.Errorf("expected maxResults 5, got %s", query.Get("maxResults"))
		}
		if query.Get("expand") != "" {
			t.Errorf("expected empty expand for non-string, got %s", query.Get("expand"))
		}
	})

	t.Run("default values", func(t *testing.T) {
		args := map[string]any{}
		query := newQueryWithCommonArgs(args)

		if query.Get("maxResults") != "10" {
			t.Errorf("expected default maxResults 10, got %s", query.Get("maxResults"))
		}
		if query.Get("startAt") != "" {
			t.Errorf("expected empty startAt, got %s", query.Get("startAt"))
		}
		if query.Get("expand") != "" {
			t.Errorf("expected empty expand, got %s", query.Get("expand"))
		}
	})
}

// TestHandleSearchIssues tests searching Jira issues using JQL.
func TestHandleSearchIssues(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/search" {
			t.Errorf("expected path /rest/api/2/search, got %s", r.URL.Path)
		}
		if r.URL.Query().Get("jql") != "project=TEST" {
			t.Errorf("expected jql project=TEST, got %s", r.URL.Query().Get("jql"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"issues":[{"key":"TEST-123","fields":{"summary":"Test Issue"}}]}`))
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handleSearchIssues(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_search_issues",
			Arguments: map[string]any{
				"jql": "project=TEST",
			},
		},
	}

	var searchResult map[string]any
	testHandlerResult(t, ctx, handler, req, &searchResult)

	if issues, ok := searchResult["issues"].([]any); ok && len(issues) > 0 {
		if issue, ok := issues[0].(map[string]any); ok {
			if issue["key"] != "TEST-123" {
				t.Errorf("expected issue key TEST-123, got %v", issue["key"])
			}
		}
	} else {
		t.Error("expected issues in search result")
	}

	t.Run("missing jql", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name:      "jira_search_issues",
				Arguments: map[string]any{},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for missing jql")
		}
	})

	t.Run("api error", func(t *testing.T) {
		errServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		}))
		defer errServer.Close()

		errClient := NewJiraClient(&JiraConfig{BaseURL: errServer.URL + "/rest", Token: "token"})
		errHandler := handleSearchIssues(errClient)
		result, _ := errHandler(ctx, req)
		if !result.IsError {
			t.Error("expected error for API 404")
		}
	})
}

// TestHandleGetIssue tests retrieving a Jira issue by key.
func TestHandleGetIssue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/issue/TEST-123" {
			t.Errorf("expected path /rest/api/2/issue/TEST-123, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"key":"TEST-123","fields":{"summary":"Test Issue"}}`))
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handleGetIssue(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_get_issue",
			Arguments: map[string]any{
				"issueKey": "TEST-123",
			},
		},
	}

	var issue map[string]any
	testHandlerResult(t, ctx, handler, req, &issue)

	if issue["key"] != "TEST-123" {
		t.Errorf("expected issue key TEST-123, got %v", issue["key"])
	}

	t.Run("missing issueKey", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name:      "jira_get_issue",
				Arguments: map[string]any{},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for missing issueKey")
		}
	})

	t.Run("invalid issueKey format", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_get_issue",
				Arguments: map[string]any{
					"issueKey": "../etc/passwd",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid issueKey format")
		}
	})
}

// TestHandleGetIssueComments tests retrieving comments for a Jira issue.
func TestHandleGetIssueComments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/issue/TEST-123/comment" {
			t.Errorf("expected path /rest/api/2/issue/TEST-123/comment, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"comments":[{"id":"1001","body":"Test comment"}]}`))
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handleGetIssueComments(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_get_issue_comments",
			Arguments: map[string]any{
				"issueKey": "TEST-123",
			},
		},
	}

	var comments map[string]any
	testHandlerResult(t, ctx, handler, req, &comments)

	if commentList, ok := comments["comments"].([]any); ok && len(commentList) > 0 {
		if comment, ok := commentList[0].(map[string]any); ok {
			if comment["id"] != "1001" {
				t.Errorf("expected comment id 1001, got %v", comment["id"])
			}
		}
	} else {
		t.Error("expected comments in result")
	}

	t.Run("with expand parameter", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" {
				t.Errorf("expected GET, got %s", r.Method)
			}
			if r.URL.Path != "/rest/api/2/issue/TEST-123/comment" {
				t.Errorf("expected path /rest/api/2/issue/TEST-123/comment, got %s", r.URL.Path)
			}
			if r.URL.Query().Get("expand") != "renderedBody" {
				t.Errorf("expected expand parameter 'renderedBody', got %s", r.URL.Query().Get("expand"))
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"comments": [{"id": "1003", "body": "Expanded comment"}]}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		handler := handleGetIssueComments(client)
		ctx := context.Background()
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_get_issue_comments",
				Arguments: map[string]any{
					"issueKey": "TEST-123",
					"expand":   "renderedBody",
				},
			},
		}

		result, err := handler(ctx, req)
		if err != nil {
			t.Fatalf("handler failed: %v", err)
		}

		if result.IsError {
			t.Fatalf("handler returned error: %v", result.Content)
		}

		var comments map[string]any
		if err := json.Unmarshal([]byte(result.Content[0].(mcp.TextContent).Text), &comments); err != nil {
			t.Fatalf("failed to unmarshal result: %v", err)
		}

		if commentList, ok := comments["comments"].([]any); ok && len(commentList) > 0 {
			if comment, ok := commentList[0].(map[string]any); ok {
				if comment["id"] != "1003" {
					t.Errorf("expected comment id 1003, got %v", comment["id"])
				}
			}
		} else {
			t.Error("expected comments in result")
		}
	})

	t.Run("invalid issueKey with slash", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_get_issue_comments",
				Arguments: map[string]any{
					"issueKey": "TEST/123",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid issueKey format")
		}
	})

	t.Run("invalid issueKey with dots", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_get_issue_comments",
				Arguments: map[string]any{
					"issueKey": "TEST..123",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid issueKey format")
		}
	})
}

// TestHandlePostIssueComment tests posting a comment on a Jira issue.
func TestHandlePostIssueComment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/rest/api/2/issue/TEST-123/comment" {
			t.Errorf("expected path /rest/api/2/issue/TEST-123/comment, got %s", r.URL.Path)
		}
		var comment Comment
		if err := json.NewDecoder(r.Body).Decode(&comment); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if comment.Body != "This is a test comment" {
			t.Errorf("expected comment body 'This is a test comment', got %s", comment.Body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1002","body":"This is a test comment"}`))
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handlePostIssueComment(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_post_issue_comment",
			Arguments: map[string]any{
				"issueKey": "TEST-123",
				"comment":  "This is a test comment",
			},
		},
	}

	var comment map[string]any
	testHandlerResult(t, ctx, handler, req, &comment)

	if comment["id"] != "1002" {
		t.Errorf("expected comment id 1002, got %v", comment["id"])
	}

	t.Run("invalid issueKey with slash", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_post_issue_comment",
				Arguments: map[string]any{
					"issueKey": "TEST/123",
					"comment":  "This is a test comment",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid issueKey format")
		}
	})

	t.Run("missing comment", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_post_issue_comment",
				Arguments: map[string]any{
					"issueKey": "TEST-123",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for missing comment")
		}
	})

	t.Run("invalid issueKey with slash", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_post_issue_comment",
				Arguments: map[string]any{
					"issueKey": "TEST/123",
					"comment":  "Test comment",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid issueKey format")
		}
	})

	t.Run("invalid issueKey with dots", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_post_issue_comment",
				Arguments: map[string]any{
					"issueKey": "TEST..123",
					"comment":  "Test comment",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid issueKey format")
		}
	})
}

// TestHandleCreateIssue tests creating a new Jira issue.
func TestHandleCreateIssue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/rest/api/2/issue" {
			t.Errorf("expected path /rest/api/2/issue, got %s", r.URL.Path)
		}
		var createReq CreateIssueRequest
		if err := json.NewDecoder(r.Body).Decode(&createReq); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if createReq.Fields.Summary != "New Issue" && createReq.Fields.Summary != "Issue with custom fields" && createReq.Fields.Summary != "Issue without description" && createReq.Fields.Summary != "Issue with invalid custom fields" && createReq.Fields.Summary != "Issue with wrong type custom fields" {
			t.Errorf("expected one of the test summaries, got %s", createReq.Fields.Summary)
		}
		if createReq.Fields.Project.Key != "TEST" {
			t.Errorf("expected project key 'TEST', got %s", createReq.Fields.Project.Key)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1003","key":"TEST-124"}`))
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handleCreateIssue(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_create_issue",
			Arguments: map[string]any{
				"projectKey":  "TEST",
				"summary":     "New Issue",
				"description": "Issue description",
				"issueTypeId": "1",
			},
		},
	}

	var issue map[string]any
	testHandlerResult(t, ctx, handler, req, &issue)

	if issue["key"] != "TEST-124" {
		t.Errorf("expected issue key TEST-124, got %v", issue["key"])
	}

	t.Run("missing required fields", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name:      "jira_create_issue",
				Arguments: map[string]any{},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for missing required fields")
		}
	})

	t.Run("with custom fields", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_create_issue",
				Arguments: map[string]any{
					"projectKey":   "TEST",
					"summary":      "Issue with custom fields",
					"issueTypeId":  "1",
					"customFields": `{"priority": {"id": "2"}, "assignee": {"name": "john.doe"}, "labels": ["urgent", "bug"]}`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})

	t.Run("missing description (optional field)", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_create_issue",
				Arguments: map[string]any{
					"projectKey":  "TEST",
					"summary":     "Issue without description",
					"issueTypeId": "1",
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil {
			t.Fatalf("handler failed: %v", err)
		}
		if result.IsError {
			t.Fatalf("handler returned error: %v", result.Content)
		}
	})

	t.Run("with invalid custom fields JSON", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_create_issue",
				Arguments: map[string]any{
					"projectKey":   "TEST",
					"summary":      "Issue with invalid custom fields",
					"issueTypeId":  "1",
					"customFields": `invalid json`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err == nil && !result.IsError {
			t.Fatalf("expected handler to fail with invalid JSON, but it succeeded")
		}
	})

	t.Run("with custom fields wrong types", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_create_issue",
				Arguments: map[string]any{
					"projectKey":   "TEST",
					"summary":      "Issue with wrong type custom fields",
					"issueTypeId":  "1",
					"customFields": `{"priority": {"id": 123}, "assignee": {"name": true}, "labels": ["string", 123]}`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})
}

// TestHandleUpdateIssue tests updating an existing Jira issue.
func TestHandleUpdateIssue(t *testing.T) {
	server := createUpdateIssueTestServer(t, func(updateReq *UpdateIssueRequest) {
		if updateReq.Fields.Summary != "Updated Issue" {
			t.Errorf("expected summary 'Updated Issue', got %s", updateReq.Fields.Summary)
		}
	})
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handleUpdateIssue(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_update_issue",
			Arguments: map[string]any{
				"issueKey": "TEST-123",
				"summary":  "Updated Issue",
			},
		},
	}

	result, err := handler(ctx, req)
	if err != nil {
		t.Fatalf("handler failed: %v", err)
	}

	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}

	t.Run("missing issueKey", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name:      "jira_update_issue",
				Arguments: map[string]any{},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for missing issueKey")
		}
	})

	t.Run("invalid issueKey format", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Name: "jira_update_issue",
				Arguments: map[string]any{
					"issueKey": "../etc/passwd",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid issueKey format")
		}
	})
}

// TestExecuteRequestErrors tests edge cases in request execution.
func TestExecuteRequestErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("invalid base URL in client", func(t *testing.T) {
		client := &JiraClient{
			config: &JiraConfig{BaseURL: "%%"},
		}
		_, err := client.executeRequest(ctx, "GET", "/path", nil, nil)
		if err == nil {
			t.Error("expected error for invalid base URL")
		}
	})

	t.Run("invalid body marshal", func(t *testing.T) {
		client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
		_, err := client.executeRequest(ctx, "POST", "/path", nil, make(chan int))
		if err == nil {
			t.Error("expected error for unmarshalable body")
		}
	})
}

// TestGetJSONErrors tests error paths in getJSON.
func TestGetJSONErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("invalid json response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{invalid-json}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{BaseURL: server.URL + "/rest", Token: "t"})
		var target map[string]any
		err := client.getJSON(ctx, "/", nil, &target)
		if err == nil {
			t.Error("expected error for invalid JSON")
		}
	})

	t.Run("api error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`error message`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{BaseURL: server.URL + "/rest", Token: "t"})
		var target map[string]any
		err := client.getJSON(ctx, "/", nil, &target)
		if err == nil || !strings.Contains(err.Error(), "API error") {
			t.Errorf("expected API error, got %v", err)
		}
	})
}

// TestDoRequestAPIError tests API errors in doRequest.
func TestDoRequestAPIError(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`internal server error`))
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{BaseURL: server.URL + "/rest", Token: "t"})
	_, err := client.doRequest(ctx, "GET", "/", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "API error (status 500)") {
		t.Errorf("expected 500 API error, got %v", err)
	}
}

// TestLoadConfigMore covers additional paths in loadConfig.
func TestLoadConfigMore(t *testing.T) {
	t.Run("valid config with JIRA_API_BASE_PATH", func(t *testing.T) {
		t.Setenv("JIRA_API_TOKEN", "test-token")
		t.Setenv("JIRA_API_BASE_PATH", "https://example.com/jira")
		config, err := loadConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if config.BaseURL != "https://example.com/jira/rest" {
			t.Errorf("expected URL with /rest, got %s", config.BaseURL)
		}
	})

	t.Run("URL without protocol", func(t *testing.T) {
		t.Setenv("JIRA_API_TOKEN", "test-token")
		t.Setenv("JIRA_BASE_URL", "example.com")
		config, err := loadConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasPrefix(config.BaseURL, "https://") {
			t.Errorf("expected https prefix, got %s", config.BaseURL)
		}
	})
}

// TestTransportErrors covers transport level errors in JiraClient.
func TestTransportErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("executeRequest connection failure", func(t *testing.T) {
		client := NewJiraClient(&JiraConfig{BaseURL: "http://invalid.local", Token: "t"})
		_, err := client.executeRequest(ctx, "GET", "/", nil, nil)
		if err == nil {
			t.Error("expected error for connection failure")
		}
	})

	t.Run("doRequest creation failure", func(t *testing.T) {
		client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
		_, err := client.executeRequest(ctx, "IDK\x7f", "/", nil, nil)
		if err == nil {
			t.Error("expected error for invalid method")
		}
	})
}

// TestHandlerAPIErrors covers where handlers receive errors from the client.
func TestHandlerAPIErrors(t *testing.T) {
	ctx := context.Background()
	// A server that just closes the connection
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("webserver doesn't support hijacking")
		}
		conn, _, _ := hj.Hijack()
		_ = conn.Close()
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{BaseURL: server.URL + "/rest", Token: "t"})

	t.Run("handleSearchIssues error", func(t *testing.T) {
		handler := handleSearchIssues(client)
		req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"jql": "project=TEST"}}}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for connection close")
		}
	})

	t.Run("handleGetIssue error", func(t *testing.T) {
		handler := handleGetIssue(client)
		req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"issueKey": "TEST-123"}}}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for connection close")
		}
	})

	t.Run("handleCreateIssue error", func(t *testing.T) {
		handler := handleCreateIssue(client)
		req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"projectKey": "TEST", "summary": "Test", "issueTypeId": "1"}}}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for connection close")
		}
	})

	t.Run("handleUpdateIssue error", func(t *testing.T) {
		handler := handleUpdateIssue(client)
		req := mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"issueKey": "TEST-123"}}}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for connection close")
		}
	})

	t.Run("handleUpdateIssue with invalid custom fields JSON", func(t *testing.T) {
		handler := handleUpdateIssue(client)
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"issueKey":     "TEST-123",
					"customFields": `invalid json`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err == nil && !result.IsError {
			t.Fatalf("expected handler to fail with invalid customFields JSON, but it succeeded")
		}
	})
}

// TestSetupServer tests the setupServer function.
func TestSetupServer(t *testing.T) {
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	s := setupServer(client)
	if s == nil {
		t.Fatal("setupServer returned nil")
	}
}

// TestDoRequestReadError tests io.Read error in doRequest.
func TestDoRequestReadError(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		// Don't write enough bytes, then close
		_, _ = w.Write([]byte("too short"))
	}))
	defer server.Close()

	client := NewJiraClient(&JiraConfig{BaseURL: server.URL + "/rest", Token: "t"})
	_, err := client.doRequest(ctx, "GET", "/", nil, nil)
	if err == nil {
		t.Error("expected error for truncated body")
	}
}

// TestRun tests the run function.
func TestRun(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		t.Setenv("JIRA_API_TOKEN", "token")
		t.Setenv("JIRA_BASE_URL", "http://localhost")
		err := run(func(s *mcpserver.MCPServer) error {
			return nil // dummy serve
		})
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("config error", func(t *testing.T) {
		t.Setenv("JIRA_API_TOKEN", "") // trigger error
		err := run(func(s *mcpserver.MCPServer) error {
			return nil
		})
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "configuration error") {
			t.Errorf("expected config error, got %v", err)
		}
	})

	t.Run("serve error", func(t *testing.T) {
		t.Setenv("JIRA_API_TOKEN", "token")
		t.Setenv("JIRA_BASE_URL", "http://localhost")
		err := run(func(s *mcpserver.MCPServer) error {
			return fmt.Errorf("serve failed")
		})
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "server error") {
			t.Errorf("expected serve error, got %v", err)
		}
	})
}

// TestHandleSearchIssuesMore covers additional paths in handleSearchIssues.
func TestHandleSearchIssuesMore(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleSearchIssues(client)

	t.Run("getArguments failure", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: "invalid",
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid arguments")
		}
	})
}

// TestHandleGetIssueMore covers additional paths in handleGetIssue.
func TestHandleGetIssueMore(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleGetIssue(client)

	t.Run("getArguments failure", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: "invalid",
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid arguments")
		}
	})

	t.Run("with expand parameter", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("expand") != "names,schema" {
				t.Errorf("expected expand names,schema, got %s", r.URL.Query().Get("expand"))
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"key":"TEST-123"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{BaseURL: server.URL + "/rest", Token: "t"})
		handler := handleGetIssue(client)
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"issueKey": "TEST-123",
					"expand":   "names,schema",
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})
}

// TestHandleCreateIssueMore covers additional paths in handleCreateIssue.
func TestHandleCreateIssueMore(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	t.Run("getArguments failure", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: "invalid",
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid arguments")
		}
	})

	t.Run("empty customFields string", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var createReq CreateIssueRequest
			if err := json.NewDecoder(r.Body).Decode(&createReq); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			if createReq.Fields.Priority != nil {
				t.Error("expected no priority for empty customFields")
			}
			if createReq.Fields.Assignee != nil {
				t.Error("expected no assignee for empty customFields")
			}
			if len(createReq.Fields.Labels) != 0 {
				t.Error("expected no labels for empty customFields")
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"1004","key":"TEST-125"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})
		handler := handleCreateIssue(client)

		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"projectKey":   "TEST",
					"summary":      "Issue with empty customFields",
					"issueTypeId":  "1",
					"customFields": "",
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})

	t.Run("nil customFields", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var createReq CreateIssueRequest
			if err := json.NewDecoder(r.Body).Decode(&createReq); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			if createReq.Fields.Priority != nil || createReq.Fields.Assignee != nil || len(createReq.Fields.Labels) != 0 {
				t.Error("expected no optional fields for nil customFields")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"1005","key":"TEST-126"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})
		handler := handleCreateIssue(client)

		args := map[string]any{
			"projectKey":  "TEST",
			"summary":     "Issue with nil customFields",
			"issueTypeId": "1",
		}
		delete(args, "customFields")

		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: args,
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})

	t.Run("empty description", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var createReq CreateIssueRequest
			if err := json.NewDecoder(r.Body).Decode(&createReq); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			if createReq.Fields.Description != "" {
				t.Errorf("expected empty description, got %q", createReq.Fields.Description)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"1006","key":"TEST-127"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})
		handler := handleCreateIssue(client)

		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"projectKey":  "TEST",
					"summary":     "Issue with empty string description",
					"issueTypeId": "1",
					"description": "",
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})

	t.Run("api error response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errorMessages":["project not found"]}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})
		handler := handleCreateIssue(client)

		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"projectKey":  "INVALID",
					"summary":     "Test Issue",
					"issueTypeId": "1",
				},
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for API error response")
		}
	})

	t.Run("only priority in customFields", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var createReq CreateIssueRequest
			if err := json.NewDecoder(r.Body).Decode(&createReq); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			if createReq.Fields.Priority == nil || createReq.Fields.Priority.ID != "3" {
				t.Error("expected priority ID '3'")
			}
			if createReq.Fields.Assignee != nil {
				t.Error("expected no assignee")
			}
			if len(createReq.Fields.Labels) != 0 {
				t.Error("expected no labels")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"1007","key":"TEST-128"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})
		handler := handleCreateIssue(client)

		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"projectKey":   "TEST",
					"summary":      "Issue with only priority",
					"issueTypeId":  "1",
					"customFields": `{"priority": {"id": "3"}}`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})

	t.Run("only assignee in customFields", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var createReq CreateIssueRequest
			if err := json.NewDecoder(r.Body).Decode(&createReq); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			if createReq.Fields.Assignee == nil || createReq.Fields.Assignee.Name != "jane.doe" {
				t.Error("expected assignee name 'jane.doe'")
			}
			if createReq.Fields.Priority != nil {
				t.Error("expected no priority")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"1008","key":"TEST-129"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})
		handler := handleCreateIssue(client)

		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"projectKey":   "TEST",
					"summary":      "Issue with only assignee",
					"issueTypeId":  "1",
					"customFields": `{"assignee": {"name": "jane.doe"}}`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})

	t.Run("only labels in customFields", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var createReq CreateIssueRequest
			if err := json.NewDecoder(r.Body).Decode(&createReq); err != nil {
				t.Fatalf("failed to decode request body: %v", err)
			}
			if len(createReq.Fields.Labels) != 2 || createReq.Fields.Labels[0] != "backend" || createReq.Fields.Labels[1] != "high-priority" {
				t.Error("expected labels ['backend', 'high-priority']")
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"1009","key":"TEST-130"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})
		handler := handleCreateIssue(client)

		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"projectKey":   "TEST",
					"summary":      "Issue with only labels",
					"issueTypeId":  "1",
					"customFields": `{"labels": ["backend", "high-priority"]}`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})
}

// TestHandleUpdateIssueMore covers additional paths in handleUpdateIssue.
func TestHandleUpdateIssueMore(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleUpdateIssue(client)

	t.Run("getArguments failure", func(t *testing.T) {
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: "invalid",
			},
		}
		result, _ := handler(ctx, req)
		if !result.IsError {
			t.Error("expected error for invalid arguments")
		}
	})

	t.Run("with custom fields", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var updateReq UpdateIssueRequest
			_ = json.NewDecoder(r.Body).Decode(&updateReq)
			if updateReq.Fields.Priority == nil || updateReq.Fields.Priority.ID != "2" {
				t.Error("expected priority to be set")
			}
			w.WriteHeader(http.StatusNoContent)
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{BaseURL: server.URL + "/rest", Token: "t"})
		handler := handleUpdateIssue(client)
		req := mcp.CallToolRequest{
			Params: mcp.CallToolParams{
				Arguments: map[string]any{
					"issueKey":     "TEST-123",
					"customFields": `{"priority": {"id": "2"}, "assignee": {"name": "john.doe"}, "labels": ["urgent", "bug"]}`,
				},
			},
		}
		result, err := handler(ctx, req)
		if err != nil || result.IsError {
			t.Fatalf("handler failed: %v, %v", err, result)
		}
	})
}

// TestGetJSONExecuteRequestError tests the executeRequest error path in getJSON.
func TestGetJSONExecuteRequestError(t *testing.T) {
	// Create a client with an invalid URL to trigger executeRequest error
	client := NewJiraClient(&JiraConfig{
		BaseURL: "://invalid-url", // Invalid URL scheme
		Token:   "test-token",
	})

	ctx := context.Background()
	var result map[string]any
	err := client.getJSON(ctx, "/test", url.Values{}, &result)

	if err == nil {
		t.Error("expected error for invalid base URL")
	} else if !strings.Contains(err.Error(), "invalid base URL") {
		t.Errorf("expected invalid base URL error, got: %v", err)
	}
}

// TestHandleGetIssueCommentsGetArgumentsError tests getArguments error path in handleGetIssueComments.
func TestHandleGetIssueCommentsGetArgumentsError(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleGetIssueComments(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: "invalid", // Not a map
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for invalid arguments")
	}
}

// TestHandleGetIssueCommentsMissingIssueKey tests missing issueKey in handleGetIssueComments.
func TestHandleGetIssueCommentsMissingIssueKey(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleGetIssueComments(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{}, // Missing issueKey
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for missing issueKey")
	}
}

// TestHandleGetIssueCommentsDoRequestError tests doRequest error path in handleGetIssueComments.
func TestHandleGetIssueCommentsDoRequestError(t *testing.T) {
	// Create a client that will fail on doRequest
	client := NewJiraClient(&JiraConfig{BaseURL: "://invalid-url", Token: "t"})
	handler := handleGetIssueComments(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"issueKey": "TEST-123",
			},
		},
	}
	result, _ := handler(context.Background(), req)
	if !result.IsError {
		t.Error("expected error for invalid URL")
	}
}

// TestHandlePostIssueCommentGetArgumentsError tests getArguments error path in handlePostIssueComment.
func TestHandlePostIssueCommentGetArgumentsError(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handlePostIssueComment(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: "invalid", // Not a map
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for invalid arguments")
	}
}

// TestHandlePostIssueCommentMissingIssueKey tests missing issueKey in handlePostIssueComment.
func TestHandlePostIssueCommentMissingIssueKey(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handlePostIssueComment(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"comment": "Test comment",
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for missing issueKey")
	}
}

// TestHandlePostIssueCommentDoRequestError tests doRequest error path in handlePostIssueComment.
func TestHandlePostIssueCommentDoRequestError(t *testing.T) {
	// Create a client that will fail on doRequest
	client := NewJiraClient(&JiraConfig{BaseURL: "://invalid-url", Token: "t"})
	handler := handlePostIssueComment(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"issueKey": "TEST-123",
				"comment":  "Test comment",
			},
		},
	}
	result, _ := handler(context.Background(), req)
	if !result.IsError {
		t.Error("expected error for invalid URL")
	}
}

// TestHandleCreateIssueMissingSummary tests missing summary in handleCreateIssue.
func TestHandleCreateIssueMissingSummary(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"projectKey":  "TEST",
				"issueTypeId": "1",
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for missing summary")
	}
}

// TestHandleCreateIssueSummaryNotString tests summary not being a string in handleCreateIssue.
func TestHandleCreateIssueSummaryNotString(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"projectKey":  "TEST",
				"summary":     12345, // Not a string
				"issueTypeId": "1",
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for non-string summary")
	}
}

// TestHandleCreateIssueSummaryEmpty tests empty summary in handleCreateIssue.
func TestHandleCreateIssueSummaryEmpty(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"projectKey":  "TEST",
				"summary":     "", // Empty string
				"issueTypeId": "1",
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for empty summary")
	}
}

// TestHandleCreateIssueMissingIssueTypeId tests missing issueTypeId in handleCreateIssue.
func TestHandleCreateIssueMissingIssueTypeId(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"projectKey": "TEST",
				"summary":    "Test",
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for missing issueTypeId")
	}
}

// TestHandleCreateIssueIssueTypeIdNotString tests issueTypeId not being a string in handleCreateIssue.
func TestHandleCreateIssueIssueTypeIdNotString(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"projectKey":  "TEST",
				"summary":     "Test Issue",
				"issueTypeId": 123, // Not a string
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for non-string issueTypeId")
	}
}

// TestHandleCreateIssueIssueTypeIdEmpty tests empty issueTypeId in handleCreateIssue.
func TestHandleCreateIssueIssueTypeIdEmpty(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"projectKey":  "TEST",
				"summary":     "Test Issue",
				"issueTypeId": "", // Empty string
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for empty issueTypeId")
	}
}

// TestHandleCreateIssueMissingProjectKey tests missing projectKey in handleCreateIssue.
func TestHandleCreateIssueMissingProjectKey(t *testing.T) {
	ctx := context.Background()
	client := NewJiraClient(&JiraConfig{BaseURL: "http://localhost", Token: "t"})
	handler := handleCreateIssue(client)

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"summary":     "Test Issue",
				"issueTypeId": "1",
			},
		},
	}
	result, _ := handler(ctx, req)
	if !result.IsError {
		t.Error("expected error for missing projectKey")
	}
}

// TestHandleUpdateIssueDescription tests updating description in handleUpdateIssue.
func TestHandleUpdateIssueDescription(t *testing.T) {
	server := createUpdateIssueTestServer(t, func(updateReq *UpdateIssueRequest) {
		if updateReq.Fields.Description != "Updated description" {
			t.Errorf("expected description 'Updated description', got %s", updateReq.Fields.Description)
		}
	})
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handleUpdateIssue(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_update_issue",
			Arguments: map[string]any{
				"issueKey":    "TEST-123",
				"description": "Updated description",
			},
		},
	}

	result, err := handler(ctx, req)
	if err != nil {
		t.Fatalf("handler failed: %v", err)
	}

	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}
}

// TestHandleUpdateIssueIssueTypeId tests updating issueTypeId in handleUpdateIssue.
func TestHandleUpdateIssueIssueTypeId(t *testing.T) {
	server := createUpdateIssueTestServer(t, func(updateReq *UpdateIssueRequest) {
		if updateReq.Fields.IssueType == nil || updateReq.Fields.IssueType.ID != "2" {
			t.Error("expected issueTypeId to be set to '2'")
		}
	})
	defer server.Close()

	client := NewJiraClient(&JiraConfig{
		BaseURL: server.URL + "/rest",
		Token:   "test-token",
	})

	handler := handleUpdateIssue(client)
	ctx := context.Background()
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "jira_update_issue",
			Arguments: map[string]any{
				"issueKey":    "TEST-123",
				"issueTypeId": "2",
			},
		},
	}

	result, err := handler(ctx, req)
	if err != nil {
		t.Fatalf("handler failed: %v", err)
	}

	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}
}

// TestRunSuccessMore tests additional success paths in run function.
func TestRunSuccessMore(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "token")
	t.Setenv("JIRA_BASE_URL", "http://localhost")

	// Test with a successful serve function
	err := run(func(s *mcpserver.MCPServer) error {
		// Verify server was set up
		if s == nil {
			t.Error("expected non-nil server")
		}
		return nil
	})
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

// TestRunWithServeStdio tests run function with mcpserver.ServeStdio pattern.
func TestRunWithServeStdio(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "token")
	t.Setenv("JIRA_BASE_URL", "http://localhost")

	// Test with a function that mimics mcpserver.ServeStdio (returns error)
	err := run(func(s *mcpserver.MCPServer) error {
		if s == nil {
			t.Error("expected non-nil server")
		}
		// Simulate what mcpserver.ServeStdio might do - return an error
		return fmt.Errorf("mock serve error")
	})
	if err == nil || !strings.Contains(err.Error(), "server error") {
		t.Errorf("expected server error, got %v", err)
	}
}

// testHandlerResult is a helper for testing handler results.
func testHandlerResult(t *testing.T, ctx context.Context, handler func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error), req mcp.CallToolRequest, target interface{}) {
	result, err := handler(ctx, req)
	if err != nil {
		t.Fatalf("handler failed: %v", err)
	}

	if result.IsError {
		t.Fatalf("handler returned error: %v", result.Content)
	}

	if err := json.Unmarshal([]byte(result.Content[0].(mcp.TextContent).Text), target); err != nil {
		t.Fatalf("failed to unmarshal result: %v", err)
	}
}

// createUpdateIssueTestServer creates a test server for update issue tests with common validation.
func createUpdateIssueTestServer(t *testing.T, validationFunc func(*UpdateIssueRequest)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/rest/api/2/issue/TEST-123" {
			t.Errorf("expected path /rest/api/2/issue/TEST-123, got %s", r.URL.Path)
		}
		var updateReq UpdateIssueRequest
		if err := json.NewDecoder(r.Body).Decode(&updateReq); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		if validationFunc != nil {
			validationFunc(&updateReq)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

// TestNewJiraClientEdgeCases tests edge cases for NewJiraClient.
func TestNewJiraClientEdgeCases(t *testing.T) {
	t.Run("client with valid config", func(t *testing.T) {
		config := &JiraConfig{
			BaseURL: "https://example.com",
			Token:   "test-token",
		}
		client := NewJiraClient(config)

		if client == nil {
			t.Fatal("NewJiraClient returned nil")
		}
		if client.config != config {
			t.Error("client config not set correctly")
		}
		if client.httpClient == nil {
			t.Error("client httpClient not initialized")
		}
		if client.httpClient.Timeout != 30*time.Second {
			t.Errorf("expected timeout 30s, got %v", client.httpClient.Timeout)
		}
	})
}

// TestExecuteRequestEdgeCases tests additional edge cases in executeRequest.
func TestExecuteRequestEdgeCases(t *testing.T) {
	ctx := context.Background()

	t.Run("valid request with query params", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("test") != "value" {
				t.Errorf("expected query param test=value, got %s", r.URL.Query().Get("test"))
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success": true}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		query := url.Values{}
		query.Set("test", "value")

		resp, err := client.executeRequest(ctx, "GET", "/test", query, nil)
		if err != nil {
			t.Fatalf("executeRequest failed: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("expected 200, got %d", resp.StatusCode)
		}
	})

	t.Run("request with body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				t.Errorf("expected POST, got %s", r.Method)
			}
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("expected Content-Type application/json, got %s", r.Header.Get("Content-Type"))
			}
			if r.Header.Get("Authorization") != "Bearer test-token" {
				t.Errorf("expected Authorization Bearer test-token, got %s", r.Header.Get("Authorization"))
			}

			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("failed to decode body: %v", err)
			}
			if body["test"] != "value" {
				t.Errorf("expected body test=value, got %v", body["test"])
			}

			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id": "123"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		body := map[string]any{"test": "value"}
		resp, err := client.executeRequest(ctx, "POST", "/test", nil, body)
		if err != nil {
			t.Fatalf("executeRequest failed: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusCreated {
			t.Errorf("expected 201, got %d", resp.StatusCode)
		}
	})

	t.Run("invalid HTTP method", func(t *testing.T) {
		client := NewJiraClient(&JiraConfig{
			BaseURL: "https://example.com",
			Token:   "test-token",
		})

		_, err := client.executeRequest(ctx, "INVALID\nMETHOD", "/test", nil, nil)
		if err == nil {
			t.Error("expected error for invalid HTTP method")
		}
	})
}

// TestDoRequestSuccessTests tests success paths in doRequest.
func TestDoRequestSuccessTests(t *testing.T) {
	ctx := context.Background()

	t.Run("successful request without body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"result": "success"}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		respBytes, err := client.doRequest(ctx, "GET", "/test", nil, nil)
		if err != nil {
			t.Fatalf("doRequest failed: %v", err)
		}

		var result map[string]any
		if err := json.Unmarshal(respBytes, &result); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}

		if result["result"] != "success" {
			t.Errorf("expected result=success, got %v", result["result"])
		}
	})

	t.Run("successful request with body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"created": true}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		body := map[string]any{"name": "test"}
		respBytes, err := client.doRequest(ctx, "POST", "/test", nil, body)
		if err != nil {
			t.Fatalf("doRequest failed: %v", err)
		}

		var result map[string]any
		if err := json.Unmarshal(respBytes, &result); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}

		if result["created"] != true {
			t.Errorf("expected created=true, got %v", result["created"])
		}
	})
}

// TestDefaultMaxResultsConstant tests the defaultMaxResults constant.
func TestDefaultMaxResultsConstant(t *testing.T) {
	// Test that newQueryWithCommonArgs uses the default
	args := map[string]any{}
	query := newQueryWithCommonArgs(args)

	if query.Get("maxResults") != "10" {
		t.Errorf("expected default maxResults 10, got %s", query.Get("maxResults"))
	}
}

// TestStructFields tests the struct field definitions and JSON tags.
func TestStructFields(t *testing.T) {
	t.Run("JiraConfig fields", func(t *testing.T) {
		config := JiraConfig{
			BaseURL: "https://example.com",
			Token:   "token",
		}

		// Test JSON marshaling
		jsonBytes, err := json.Marshal(config)
		if err != nil {
			t.Fatalf("failed to marshal JiraConfig: %v", err)
		}

		var unmarshaled JiraConfig
		if err := json.Unmarshal(jsonBytes, &unmarshaled); err != nil {
			t.Fatalf("failed to unmarshal JiraConfig: %v", err)
		}

		if unmarshaled.BaseURL != config.BaseURL {
			t.Errorf("BaseURL mismatch: got %s, want %s", unmarshaled.BaseURL, config.BaseURL)
		}
		if unmarshaled.Token != config.Token {
			t.Errorf("Token mismatch: got %s, want %s", unmarshaled.Token, config.Token)
		}
	})

	t.Run("Issue struct with JSON tags", func(t *testing.T) {
		issue := Issue{
			ID:  "123",
			Key: "PROJ-123",
			Fields: &IssueFields{
				Summary:     "Test Issue",
				Description: "Test Description",
				Project:     &ProjectRef{Key: "PROJ"},
				IssueType:   &IssueTypeRef{ID: "1"},
				Priority:    &PriorityRef{ID: "2"},
				Assignee:    &UserRef{Name: "user@example.com"},
				Labels:      []string{"bug", "urgent"},
			},
		}

		// Test JSON marshaling
		jsonBytes, err := json.Marshal(issue)
		if err != nil {
			t.Fatalf("failed to marshal Issue: %v", err)
		}

		var unmarshaled Issue
		if err := json.Unmarshal(jsonBytes, &unmarshaled); err != nil {
			t.Fatalf("failed to unmarshal Issue: %v", err)
		}

		if unmarshaled.ID != issue.ID {
			t.Errorf("ID mismatch: got %s, want %s", unmarshaled.ID, issue.ID)
		}
		if unmarshaled.Key != issue.Key {
			t.Errorf("Key mismatch: got %s, want %s", unmarshaled.Key, issue.Key)
		}
		if unmarshaled.Fields.Summary != issue.Fields.Summary {
			t.Errorf("Summary mismatch: got %s, want %s", unmarshaled.Fields.Summary, issue.Fields.Summary)
		}
	})
}

// TestContextCancellation tests context cancellation behavior.
func TestContextCancellation(t *testing.T) {
	t.Run("executeRequest with cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		client := NewJiraClient(&JiraConfig{
			BaseURL: "https://example.com",
			Token:   "test-token",
		})

		_, err := client.executeRequest(ctx, "GET", "/test", nil, nil)
		if err == nil {
			t.Error("expected error for cancelled context")
		} else if !strings.Contains(err.Error(), "context canceled") && !strings.Contains(err.Error(), "request failed") {
			t.Errorf("expected context cancellation error, got: %v", err)
		}
	})

	t.Run("doRequest with cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		client := NewJiraClient(&JiraConfig{
			BaseURL: "https://example.com",
			Token:   "test-token",
		})

		_, err := client.doRequest(ctx, "GET", "/test", nil, nil)
		if err == nil {
			t.Error("expected error for cancelled context")
		}
	})

	t.Run("getJSON with cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		client := NewJiraClient(&JiraConfig{
			BaseURL: "https://example.com",
			Token:   "test-token",
		})

		var result map[string]any
		err := client.getJSON(ctx, "/test", nil, &result)
		if err == nil {
			t.Error("expected error for cancelled context")
		}
	})
}

// TestAdditionalEdgeCases tests additional edge cases to improve overall coverage.
func TestAdditionalEdgeCases(t *testing.T) {
	t.Run("executeRequest with context timeout", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
		defer cancel()

		client := NewJiraClient(&JiraConfig{
			BaseURL: "https://httpbin.org/delay/5", // Will take longer than timeout
			Token:   "test-token",
		})

		_, err := client.executeRequest(ctx, "GET", "/test", nil, nil)
		if err == nil {
			t.Error("expected error for context timeout")
		}
		// Timeout errors can have different messages
	})

	t.Run("doRequest with large response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			// Write a large JSON response
			largeData := make([]string, 1000)
			for i := range largeData {
				largeData[i] = fmt.Sprintf(`"item%d": "data%d"`, i, i)
			}
			jsonData := fmt.Sprintf(`{%s}`, strings.Join(largeData, ","))
			_, _ = w.Write([]byte(jsonData))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		respBytes, err := client.doRequest(context.Background(), "GET", "/test", nil, nil)
		if err != nil {
			t.Fatalf("doRequest failed: %v", err)
		}

		// Should be able to handle large responses
		if len(respBytes) == 0 {
			t.Error("expected non-empty response")
		}
	})

	t.Run("getJSON with valid JSON", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"nested": {"field": "value", "number": 42}, "array": [1, 2, 3]}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		var result map[string]any
		err := client.getJSON(context.Background(), "/test", nil, &result)
		if err != nil {
			t.Fatalf("getJSON failed: %v", err)
		}

		if nested, ok := result["nested"].(map[string]any); ok {
			if nested["field"] != "value" {
				t.Errorf("expected nested.field='value', got %v", nested["field"])
			}
		} else {
			t.Error("expected nested object")
		}
	})

	t.Run("executeRequest with headers", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Verify required headers are set
			auth := r.Header.Get("Authorization")
			contentType := r.Header.Get("Content-Type")
			accept := r.Header.Get("Accept")

			if auth != "Bearer test-token" {
				t.Errorf("expected Authorization 'Bearer test-token', got %s", auth)
			}
			if contentType != "application/json" {
				t.Errorf("expected Content-Type 'application/json', got %s", contentType)
			}
			if accept != "application/json" {
				t.Errorf("expected Accept 'application/json', got %s", accept)
			}

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success": true}`))
		}))
		defer server.Close()

		client := NewJiraClient(&JiraConfig{
			BaseURL: server.URL + "/rest",
			Token:   "test-token",
		})

		resp, err := client.executeRequest(context.Background(), "GET", "/test", nil, nil)
		if err != nil {
			t.Fatalf("executeRequest failed: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("expected 200, got %d", resp.StatusCode)
		}
	})

	t.Run("newQueryWithCommonArgs edge cases", func(t *testing.T) {
		testCases := []struct {
			name     string
			args     map[string]any
			expected map[string]string
		}{
			{
				name:     "empty args",
				args:     map[string]any{},
				expected: map[string]string{"maxResults": "10"},
			},
			{
				name: "numeric zero values",
				args: map[string]any{
					"maxResults": float64(0),
					"startAt":    float64(0),
				},
				expected: map[string]string{
					"maxResults": "0",
					"startAt":    "0",
				},
			},
			{
				name: "expand empty string",
				args: map[string]any{
					"expand": "",
				},
				expected: map[string]string{
					"maxResults": "10",
					// expand should not be set when empty
				},
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				query := newQueryWithCommonArgs(tc.args)

				for key, expectedValue := range tc.expected {
					if actualValue := query.Get(key); actualValue != expectedValue {
						t.Errorf("expected %s=%s, got %s", key, expectedValue, actualValue)
					}
				}

				// Check that expand is not set when empty
				if tc.args["expand"] == "" && query.Get("expand") != "" {
					t.Error("expected expand to not be set when empty")
				}
			})
		}
	})
}
