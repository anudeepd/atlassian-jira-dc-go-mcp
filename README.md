# Atlassian Jira Data Center MCP Server (Go)

[![Go Version](https://img.shields.io/badge/Go-1.25.5-blue.svg)](https://golang.org)
[![MCP](https://img.shields.io/badge/MCP-0.43.2-green.svg)](https://github.com/mark3labs/mcp-go)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A Model Context Protocol (MCP) server implementation in Go for interacting with Atlassian Jira Data Center edition. This server enables AI assistants and other MCP clients to search, retrieve, create, and update Jira issues programmatically.

> **Note**: This is a Go rewrite of the original TypeScript implementation. Special thanks to [b1ff/atlassian-dc-mcp](https://github.com/b1ff/atlassian-dc-mcp) for the original implementation that inspired this project.

## Features

- **Issue Search**: Search for issues using JQL (Jira Query Language) with powerful filtering options
- **Issue Management**: Retrieve, create, and update Jira issues with full field support
- **Comment Management**: Get issue comments and post new comments on issues
- **Custom Fields**: Support for custom fields including priority, assignee, and labels
- **Secure Authentication**: Bearer token authentication support
- **High Performance**: Built with Go for speed and efficiency
- **Zero Dependencies**: Minimal external dependencies, uses standard library where possible

## Tools

The server provides the following MCP tools:

### `jira_search_issues`
Search for JIRA issues using JQL in the JIRA Data Center edition instance.

**Arguments:**
- `jql` (string, required): JQL query string
- `maxResults` (number, optional): Maximum number of results to return (default: 50)
- `startAt` (number, optional): Index of the first result to return
- `expand` (string, optional): Comma separated fields to expand

### `jira_get_issue`
Get details of a JIRA issue by its key from the JIRA Data Center edition instance.

**Arguments:**
- `issueKey` (string, required): JIRA issue key (e.g., PROJ-123)
- `expand` (string, optional): Comma separated fields to expand

### `jira_get_issue_comments`
Get comments of a JIRA issue by its key from the JIRA Data Center edition instance.

**Arguments:**
- `issueKey` (string, required): JIRA issue key (e.g., PROJ-123)
- `expand` (string, optional): Comma separated fields to expand

### `jira_post_issue_comment`
Post a comment on a JIRA issue in the JIRA Data Center edition instance.

**Arguments:**
- `issueKey` (string, required): JIRA issue key (e.g., PROJ-123)
- `comment` (string, required): Comment text in the format suitable for JIRA DATA CENTER edition (JIRA Wiki Markup)

### `jira_create_issue`
Create a new JIRA issue in the JIRA Data Center edition instance.

**Arguments:**
- `projectKey` (string, required): Project key (e.g., PROJ)
- `summary` (string, required): Issue summary
- `description` (string, optional): Issue description in the format suitable for JIRA DATA CENTER edition (JIRA Wiki Markup)
- `issueTypeId` (string, required): Issue type id (e.g. id of Task, Bug, Story). Should be found first a correct number for specific JIRA installation
- `customFields` (string, optional): Optional custom fields as key-value pairs. Examples: {'customfield_10001': 'Custom Value', 'priority': {'id': '1'}, 'assignee': {'name': 'john.doe'}, 'labels': ['urgent', 'bug']}

### `jira_update_issue`
Update an existing JIRA issue in the JIRA Data Center edition instance.

**Arguments:**
- `issueKey` (string, required): JIRA issue key (e.g., PROJ-123)
- `summary` (string, optional): New summary (optional)
- `description` (string, optional): New description in JIRA Wiki Markup (optional)
- `issueTypeId` (string, optional): New issue type id (optional)
- `customFields` (string, optional): Optional custom fields to update as key-value pairs. Examples: {'customfield_10001': 'Custom Value', 'priority': {'id': '1'}, 'assignee': {'name': 'john.doe'}, 'labels': ['urgent', 'bug']}

## Usage Modes (MCP Configuration)

> If you are unsure which option to choose:
> - Use **Pre-built Binary** if you don't use Go
> - Use **go install** if you are a Go developer

This MCP server can be used in **three supported ways**.
Choose **one** based on how you want to install and run it.

### Option 1: Using a Pre-Built Binary (Recommended for non-Go users)

#### Install

Download the appropriate binary from the
[Releases page](https://github.com/anudeepd/atlassian-jira-dc-go-mcp/releases)
and place it somewhere on your system (e.g. `/usr/local/bin`).

```bash
chmod +x atlassian-jira-dc-go-mcp
```

#### MCP Configuration

```json
{
  "mcpServers": {
    "jira": {
      "command": "/usr/local/bin/atlassian-jira-dc-go-mcp",
      "env": {
        "JIRA_API_TOKEN": "your-api-token",
        "JIRA_BASE_URL": "https://jira.example.com"
      }
    }
  }
}
```



### Option 2: Using `go install` (Recommended for Go users)

#### Install

```bash
go install github.com/anudeepd/atlassian-jira-dc-go-mcp@latest
```

Ensure `$GOBIN` (or `~/go/bin`) is in your `PATH`.

```bash
export PATH="$HOME/go/bin:$PATH"
```

#### MCP Configuration

Because the binary is on your `PATH`, you only need the command name:

```json
{
  "mcpServers": {
    "jira": {
      "command": "atlassian-jira-dc-go-mcp",
      "env": {
        "JIRA_API_TOKEN": "your-api-token",
        "JIRA_BASE_URL": "https://jira.example.com"
      }
    }
  }
}
```



### Option 3: Running from Source (Development / Contribution)

#### Run directly

```bash
git clone https://github.com/anudeepd/atlassian-jira-dc-go-mcp.git
cd atlassian-jira-dc-go-mcp
go run .
```

#### MCP Configuration (not recommended for production)

```json
{
  "mcpServers": {
    "jira-dev": {
      "command": "go",
      "args": ["run", "."],
      "cwd": "/path/to/atlassian-jira-dc-go-mcp",
      "env": {
        "JIRA_API_TOKEN": "your-api-token",
        "JIRA_BASE_URL": "https://jira.example.com"
      }
    }
  }
}
```



## Configuration

The server requires the following environment variables:

### Required Variables

- `JIRA_API_TOKEN`: Your Jira API token (Bearer token)
- `JIRA_BASE_URL`: The base URL of your Jira instance (e.g., `https://jira.example.com`)

### Alternative URL Variables

You can also use one of these instead of `JIRA_BASE_URL`:
- `JIRA_API_BASE_PATH`: Full API path
- `JIRA_HOST`: Just the hostname (will be prefixed with `https://`)

The server will automatically append `/rest` to the base URL if not present.

### Example Configuration

```bash
export JIRA_API_TOKEN="your-api-token-here"
export JIRA_BASE_URL="https://jira.example.com"
```

## Development

### Running Tests

```bash
# Run all tests
go test -v

# Run tests with coverage
go test -v -cover

# Generate coverage report
go test -coverprofile=coverage.out
go tool cover -html=coverage.out
```

### Building

```bash
# Build for current platform
go build .

# Build for multiple platforms
./build.sh
```

The `build.sh` script creates binaries for:
- Linux (amd64, arm64)
- macOS (amd64, arm64)
- Windows (amd64, arm64)

### Building with older Go versions

If you are using an older version of Go (e.g., 1.24) and cannot upgrade, you can modify the `go.mod` file:

1. Clone the repository:
   ```bash
   git clone https://github.com/anudeepd/atlassian-jira-dc-go-mcp.git
   cd atlassian-jira-dc-go-mcp
   ```

2. Edit the Go version in `go.mod`:
   ```bash
   go mod edit -go=1.24
   ```

3. Tidy the modules:
   ```bash
   go mod tidy
   ```

4. Build the project:
   ```bash
   go build .
   ```

## Project Structure

```
.
├── main.go           # Main server implementation
├── main_test.go      # Comprehensive test suite
├── go.mod            # Go module dependencies
├── go.sum            # Dependency checksums
├── build.sh          # Multi-platform build script
└── README.md         # This file
```

## API Reference

### Jira REST API

This server uses the Jira Data Center REST API v2. For more information about the API endpoints and JQL syntax, see:

- [Jira REST API Documentation](https://developer.atlassian.com/server/jira/platform/rest-apis/)
- [Jira Query Language (JQL)](https://support.atlassian.com/jira-service-management-cloud/docs/use-advanced-search-with-jira-query-language-jql/)

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add some amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## License

This project is licensed under the MIT License - see the LICENSE file for details.

## Acknowledgments

- Original TypeScript implementation: [b1ff/atlassian-dc-mcp](https://github.com/b1ff/atlassian-dc-mcp)
- MCP Go SDK: [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go)
- Model Context Protocol: [Anthropic MCP](https://modelcontextprotocol.io/)

## Support

For issues, questions, or contributions, please open an issue on GitHub.

