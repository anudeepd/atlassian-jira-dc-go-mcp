package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

// JiraConfig holds the configuration for the Jira client.
type JiraConfig struct {
	BaseURL string
	Token   string
}

const (
	// defaultMaxResults is the default number of results for paginated requests.
	defaultMaxResults = 10
)

// loadConfig loads configuration from environment variables.
func loadConfig() (*JiraConfig, error) {
	token := os.Getenv("JIRA_API_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("JIRA_API_TOKEN environment variable is required")
	}

	rawURL := os.Getenv("JIRA_BASE_URL")
	if rawURL == "" {
		rawURL = os.Getenv("JIRA_API_BASE_PATH")
	}
	if rawURL == "" {
		rawURL = os.Getenv("JIRA_HOST")
	}

	if rawURL == "" {
		return nil, fmt.Errorf("JIRA_BASE_URL (or JIRA_HOST) environment variable is required")
	}

	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	if !strings.HasPrefix(u.Scheme, "http") {
		return nil, fmt.Errorf("base URL must use http or https scheme")
	}

	if !strings.Contains(u.Path, "/rest") {
		u.Path = strings.TrimSuffix(u.Path, "/") + "/rest"
	}

	return &JiraConfig{
		BaseURL: u.String(),
		Token:   token,
	}, nil
}

// JiraClient is a client for the Jira API.
type JiraClient struct {
	config     *JiraConfig
	httpClient *http.Client
}

// NewJiraClient creates a new instance of JiraClient with a default timeout.
func NewJiraClient(config *JiraConfig) *JiraClient {
	return &JiraClient{
		config: config,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// executeRequest performs an authenticated HTTP request and returns the response.
// The caller is responsible for closing the response body.
func (c *JiraClient) executeRequest(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	u, err := url.Parse(c.config.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	u = u.JoinPath(path)

	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		jsonBytes, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewBuffer(jsonBytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.config.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	return resp, nil
}

// doRequest performs an authenticated HTTP request and returns the body as bytes.
// It handles basic error checking and limits the response size.
func (c *JiraClient) doRequest(ctx context.Context, method, path string, query url.Values, body any) ([]byte, error) {
	resp, err := c.executeRequest(ctx, method, path, query, body)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBytes))
	}

	return respBytes, nil
}

// getJSON is a helper to perform a GET request and unmarshal the result into a target object efficiently.
func (c *JiraClient) getJSON(ctx context.Context, path string, query url.Values, target any) error {
	resp, err := c.executeRequest(ctx, "GET", path, query, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 400 {
		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBytes))
	}

	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("failed to decode JSON: %w", err)
	}
	return nil
}

// ProjectRef represents a reference to a Jira project in API responses/requests.
type ProjectRef struct {
	Key string `json:"key"`
}

// IssueTypeRef represents a reference to a Jira issue type.
type IssueTypeRef struct {
	ID string `json:"id"`
}

// UserRef represents a reference to a Jira user.
type UserRef struct {
	Name string `json:"name,omitempty"`
}

// PriorityRef represents a reference to a Jira priority.
type PriorityRef struct {
	ID string `json:"id,omitempty"`
}

// Comment represents a Jira comment structure.
type Comment struct {
	Body string `json:"body"`
}

// IssueFields represents the fields of a Jira issue.
type IssueFields struct {
	Summary     string        `json:"summary,omitempty"`
	Description string        `json:"description,omitempty"`
	Project     *ProjectRef   `json:"project,omitempty"`
	IssueType   *IssueTypeRef `json:"issuetype,omitempty"`
	Priority    *PriorityRef  `json:"priority,omitempty"`
	Assignee    *UserRef      `json:"assignee,omitempty"`
	Labels      []string      `json:"labels,omitempty"`
	Comment     *Comment      `json:"comment,omitempty"`
}

// Issue represents a Jira issue structure.
type Issue struct {
	ID     string       `json:"id,omitempty"`
	Key    string       `json:"key,omitempty"`
	Fields *IssueFields `json:"fields,omitempty"`
}

// CreateIssueRequest represents a request to create a Jira issue.
type CreateIssueRequest struct {
	Fields *IssueFields `json:"fields"`
}

// UpdateIssueRequest represents a request to update a Jira issue.
type UpdateIssueRequest struct {
	Fields *IssueFields `json:"fields"`
}

// getArguments helper extracts the "arguments" dictionary from an MCP tool request.
func getArguments(req mcp.CallToolRequest) (map[string]any, error) {
	if req.Params.Arguments == nil {
		return make(map[string]any), nil
	}
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("arguments are not a JSON object")
	}
	return args, nil
}

// validateAndExtractIssueKey validates and extracts issueKey from arguments.
func validateAndExtractIssueKey(args map[string]any) (string, error) {
	issueKey, ok := args["issueKey"].(string)
	if !ok || issueKey == "" {
		return "", fmt.Errorf("issueKey must be a string and is required")
	}

	if strings.Contains(issueKey, "/") || strings.Contains(issueKey, "..") {
		return "", fmt.Errorf("invalid issueKey format")
	}

	return issueKey, nil
}

// processCustomFields parses and processes custom fields from arguments.
func processCustomFields(args map[string]any) (*PriorityRef, *UserRef, []string, error) {
	var customFields map[string]any
	if customFieldsStr, ok := args["customFields"].(string); ok && customFieldsStr != "" {
		if err := json.Unmarshal([]byte(customFieldsStr), &customFields); err != nil {
			return nil, nil, nil, fmt.Errorf("invalid customFields JSON: %v", err)
		}
	}

	var priority *PriorityRef
	var assignee *UserRef
	var labels []string

	if customFields != nil {
		if p, ok := customFields["priority"].(map[string]any); ok {
			if id, ok := p["id"].(string); ok {
				priority = &PriorityRef{ID: id}
			}
		}
		if a, ok := customFields["assignee"].(map[string]any); ok {
			if name, ok := a["name"].(string); ok {
				assignee = &UserRef{Name: name}
			}
		}
		if l, ok := customFields["labels"].([]any); ok {
			for _, label := range l {
				if labelStr, ok := label.(string); ok {
					labels = append(labels, labelStr)
				}
			}
		}
	}

	return priority, assignee, labels, nil
}

// validateIssueKeyAndBuildQuery validates issueKey and builds query with expand parameter.
func validateIssueKeyAndBuildQuery(args map[string]any) (string, url.Values, error) {
	issueKey, err := validateAndExtractIssueKey(args)
	if err != nil {
		return "", nil, err
	}

	query := url.Values{}
	if expand, ok := args["expand"].(string); ok && expand != "" {
		query.Set("expand", expand)
	}

	return issueKey, query, nil
}

// newQueryWithCommonArgs helper creates a url.Values object and populates it with common pagination and expansion parameters.
func newQueryWithCommonArgs(args map[string]any) url.Values {
	query := url.Values{}
	if maxResults, ok := args["maxResults"].(float64); ok {
		query.Set("maxResults", fmt.Sprintf("%d", int(maxResults)))
	} else {
		query.Set("maxResults", fmt.Sprintf("%d", defaultMaxResults))
	}
	if startAt, ok := args["startAt"].(float64); ok {
		query.Set("startAt", fmt.Sprintf("%d", int(startAt)))
	}
	if expand, ok := args["expand"].(string); ok && expand != "" {
		query.Set("expand", expand)
	}
	return query
}

// handleSearchIssues returns a tool handler for searching Jira issues using JQL.
func handleSearchIssues(client *JiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := getArguments(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		jql, ok := args["jql"].(string)
		if !ok || jql == "" {
			return mcp.NewToolResultError("jql must be a string and is required"), nil
		}

		query := newQueryWithCommonArgs(args)
		query.Set("jql", jql)

		resp, err := client.doRequest(ctx, "GET", "/api/2/search", query, nil)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("error searching issues: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resp)), nil
	}
}

// handleGetIssue returns a tool handler for retrieving a Jira issue by its key.
func handleGetIssue(client *JiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := getArguments(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		issueKey, query, err := validateIssueKeyAndBuildQuery(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		resp, err := client.doRequest(ctx, "GET", "/api/2/issue/"+issueKey, query, nil)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("error getting issue: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resp)), nil
	}
}

// handleGetIssueComments returns a tool handler for retrieving comments for a Jira issue.
func handleGetIssueComments(client *JiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := getArguments(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		issueKey, query, err := validateIssueKeyAndBuildQuery(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		resp, err := client.doRequest(ctx, "GET", "/api/2/issue/"+issueKey+"/comment", query, nil)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("error getting comments: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resp)), nil
	}
}

// handlePostIssueComment returns a tool handler for posting a comment on a Jira issue.
func handlePostIssueComment(client *JiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := getArguments(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		issueKey, ok := args["issueKey"].(string)
		if !ok || issueKey == "" {
			return mcp.NewToolResultError("issueKey must be a string and is required"), nil
		}

		comment, ok := args["comment"].(string)
		if !ok || comment == "" {
			return mcp.NewToolResultError("comment must be a string and is required"), nil
		}

		if strings.Contains(issueKey, "/") || strings.Contains(issueKey, "..") {
			return mcp.NewToolResultError("invalid issueKey format"), nil
		}

		payload := Comment{
			Body: comment,
		}

		resp, err := client.doRequest(ctx, "POST", "/api/2/issue/"+issueKey+"/comment", nil, payload)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("error posting issue comment: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resp)), nil
	}
}

// handleCreateIssue returns a tool handler for creating a new Jira issue.
func handleCreateIssue(client *JiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := getArguments(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		projectKey, ok := args["projectKey"].(string)
		if !ok || projectKey == "" {
			return mcp.NewToolResultError("projectKey is required"), nil
		}

		summary, ok := args["summary"].(string)
		if !ok || summary == "" {
			return mcp.NewToolResultError("summary is required"), nil
		}

		description, _ := args["description"].(string)

		issueTypeId, ok := args["issueTypeId"].(string)
		if !ok || issueTypeId == "" {
			return mcp.NewToolResultError("issueTypeId is required"), nil
		}

		fields := &IssueFields{
			Summary:     summary,
			Description: description,
			Project:     &ProjectRef{Key: projectKey},
			IssueType:   &IssueTypeRef{ID: issueTypeId},
		}

		priority, assignee, labels, err := processCustomFields(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if priority != nil {
			fields.Priority = priority
		}
		if assignee != nil {
			fields.Assignee = assignee
		}
		if labels != nil {
			fields.Labels = labels
		}

		payload := CreateIssueRequest{
			Fields: fields,
		}

		resp, err := client.doRequest(ctx, "POST", "/api/2/issue", nil, payload)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("error creating issue: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resp)), nil
	}
}

// handleUpdateIssue returns a tool handler for updating an existing Jira issue.
func handleUpdateIssue(client *JiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := getArguments(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		issueKey, err := validateAndExtractIssueKey(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		fields := &IssueFields{}

		if summary, ok := args["summary"].(string); ok && summary != "" {
			fields.Summary = summary
		}
		if description, ok := args["description"].(string); ok && description != "" {
			fields.Description = description
		}
		if issueTypeId, ok := args["issueTypeId"].(string); ok && issueTypeId != "" {
			fields.IssueType = &IssueTypeRef{ID: issueTypeId}
		}

		priority, assignee, labels, err := processCustomFields(args)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if priority != nil {
			fields.Priority = priority
		}
		if assignee != nil {
			fields.Assignee = assignee
		}
		if labels != nil {
			fields.Labels = labels
		}

		payload := UpdateIssueRequest{
			Fields: fields,
		}

		resp, err := client.doRequest(ctx, "PUT", "/api/2/issue/"+issueKey, nil, payload)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("error updating issue: %v", err)), nil
		}

		return mcp.NewToolResultText(string(resp)), nil
	}
}

// setupServer configures the MCP server and returns it.
func setupServer(client *JiraClient) *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(
		"atlassian-jira-dc-go-mcp",
		"1.0.0",
		mcpserver.WithToolCapabilities(true),
	)

	s.AddTool(mcp.NewTool("jira_search_issues",
		mcp.WithDescription("Search for JIRA issues using JQL in the JIRA Data Center edition instance"),
		mcp.WithString("jql", mcp.Required(), mcp.Description("JQL query string")),
		mcp.WithNumber("maxResults", mcp.Description("Maximum number of results to return")),
		mcp.WithNumber("startAt", mcp.Description("Index of first result to return")),
		mcp.WithString("expand", mcp.Description("Fields to expand")),
	), handleSearchIssues(client))

	s.AddTool(mcp.NewTool("jira_get_issue",
		mcp.WithDescription("Get details of a JIRA issue by its key from the JIRA Data Center edition instance"),
		mcp.WithString("issueKey", mcp.Required(), mcp.Description("JIRA issue key (e.g., PROJ-123)")),
		mcp.WithString("expand", mcp.Description("Comma separated fields to expand")),
	), handleGetIssue(client))

	s.AddTool(mcp.NewTool("jira_get_issue_comments",
		mcp.WithDescription("Get comments of a JIRA issue by its key from the JIRA Data Center edition instance"),
		mcp.WithString("issueKey", mcp.Required(), mcp.Description("JIRA issue key (e.g., PROJ-123)")),
		mcp.WithString("expand", mcp.Description("Comma separated fields to expand")),
	), handleGetIssueComments(client))

	s.AddTool(mcp.NewTool("jira_post_issue_comment",
		mcp.WithDescription("Post a comment on a JIRA issue in the JIRA Data Center edition instance"),
		mcp.WithString("issueKey", mcp.Required(), mcp.Description("JIRA issue key (e.g., PROJ-123)")),
		mcp.WithString("comment", mcp.Required(), mcp.Description("Comment text in the format suitable for JIRA DATA CENTER edition (JIRA Wiki Markup).")),
	), handlePostIssueComment(client))

	s.AddTool(mcp.NewTool("jira_create_issue",
		mcp.WithDescription("Create a new JIRA issue in the JIRA Data Center edition instance"),
		mcp.WithString("projectKey", mcp.Required(), mcp.Description("Project key (e.g., PROJ)")),
		mcp.WithString("summary", mcp.Required(), mcp.Description("Issue summary")),
		mcp.WithString("description", mcp.Description("Issue description in the format suitable for JIRA DATA CENTER edition (JIRA Wiki Markup).")),
		mcp.WithString("issueTypeId", mcp.Required(), mcp.Description("Issue type id (e.g. id of Task, Bug, Story). Should be found first a correct number for specific JIRA installation.")),
		mcp.WithString("customFields", mcp.Description("Optional custom fields as key-value pairs. Examples: {'customfield_10001': 'Custom Value', 'priority': {'id': '1'}, 'assignee': {'name': 'john.doe'}, 'labels': ['urgent', 'bug']}")),
	), handleCreateIssue(client))

	s.AddTool(mcp.NewTool("jira_update_issue",
		mcp.WithDescription("Update an existing JIRA issue in the JIRA Data Center edition instance"),
		mcp.WithString("issueKey", mcp.Required(), mcp.Description("JIRA issue key (e.g., PROJ-123)")),
		mcp.WithString("summary", mcp.Description("New summary (optional)")),
		mcp.WithString("description", mcp.Description("New description in JIRA Wiki Markup (optional)")),
		mcp.WithString("issueTypeId", mcp.Description("New issue type id (optional)")),
		mcp.WithString("customFields", mcp.Description("Optional custom fields to update as key-value pairs. Examples: {'customfield_10001': 'Custom Value', 'priority': {'id': '1'}, 'assignee': {'name': 'john.doe'}, 'labels': ['urgent', 'bug']}")),
	), handleUpdateIssue(client))

	return s
}

type serveFunc func(*mcpserver.MCPServer) error

func run(serve serveFunc) error {
	config, err := loadConfig()
	if err != nil {
		return fmt.Errorf("configuration error: %v", err)
	}

	client := NewJiraClient(config)
	s := setupServer(client)

	if err := serve(s); err != nil {
		return fmt.Errorf("server error: %v", err)
	}
	return nil
}

func main() {
	if err := run(func(s *mcpserver.MCPServer) error {
		return mcpserver.ServeStdio(s)
	}); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}
