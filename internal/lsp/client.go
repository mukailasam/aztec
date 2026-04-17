// Package lsp provides Language Server Protocol integration for code intelligence.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ============== LSP Protocol Types ==============

// ServerType represents the type of language server
type ServerType string

const (
	ServerGo         ServerType = "gopls"
	ServerTypeScript ServerType = "typescript-language-server"
	ServerPython     ServerType = "pyright"
	ServerRust       ServerType = "rust-analyzer"
	ServerJava       ServerType = "jdtls"
	ServerCSharp     ServerType = "omnisharp"
)

// ServerConfig configures an LSP server
type ServerConfig struct {
	Type        ServerType     `json:"type"`
	Command     string         `json:"command"`
	Args        []string       `json:"args"`
	RootURI     string         `json:"root_uri"`
	Env         []string       `json:"env"`
	Initialized bool           `json:"initialized"`
	Options     map[string]any `json:"options"`
}

// ServerCapabilities represents server capabilities
type ServerCapabilities struct {
	TextDocumentSync    any `json:"textDocumentSync,omitempty"`
	CompletionProvider  any `json:"completionProvider,omitempty"`
	HoverProvider       any `json:"hoverProvider,omitempty"`
	DefinitionProvider  any `json:"definitionProvider,omitempty"`
	ReferencesProvider  any `json:"referencesProvider,omitempty"`
	DocumentSymbolProvider any `json:"documentSymbolProvider,omitempty"`
}

// InitializeParams for LSP initialize request
type InitializeParams struct {
	ProcessID    int32             `json:"processId"`
	ClientInfo   *ClientInfo       `json:"clientInfo,omitempty"`
	RootURI      string            `json:"rootUri"`
	Capabilities map[string]any    `json:"capabilities,omitempty"`
}

// ClientInfo identifies the client
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// TextDocumentItem for didOpen
type TextDocumentItem struct {
	URI     string `json:"uri"`
	Version int32  `json:"version"`
	Text    string `json:"text"`
}

// VersionedTextDocumentIdentifier for didChange
type VersionedTextDocumentIdentifier struct {
	TextDocumentIdentifier
	Version int32 `json:"version"`
}

// TextDocumentIdentifier identifies a document
type TextDocumentIdentifier struct {
	URI string `json:"uri"`
}

// Position in a document
type Position struct {
	Line      uint `json:"line"`
	Character uint `json:"character"`
}

// Range in a document
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Location represents a location in a file
type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// LocationLink for definition links
type LocationLink struct {
	OriginSelectionRange *Range `json:"originSelectionRange,omitempty"`
	TargetURI            string `json:"targetUri"`
	TargetRange          Range  `json:"targetRange"`
	TargetSelectionRange Range  `json:"targetSelectionRange"`
}

// TextDocumentContentChangeEvent for didChange
type TextDocumentContentChangeEvent struct {
	Text *string `json:"text"`
}

// DidChangeTextDocumentParams for document changes
type DidChangeTextDocumentParams struct {
	TextDocument   VersionedTextDocumentIdentifier  `json:"textDocument"`
	ContentChanges []TextDocumentContentChangeEvent `json:"contentChanges"`
}

// DidCloseTextDocumentParams for document close
type DidCloseTextDocumentParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
}

// DefinitionParams for go-to-definition
type DefinitionParams struct {
	TextDocumentPositionParams
}

// ReferenceParams for find-references
type ReferenceParams struct {
	TextDocumentPositionParams
	Context ReferenceContext `json:"context"`
}

// ReferenceContext for find-references
type ReferenceContext struct {
	IncludeDeclaration bool `json:"includeDeclaration"`
}

// HoverParams for hover
type HoverParams struct {
	TextDocumentPositionParams
}

// DocumentSymbolParams for document symbols
type DocumentSymbolParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
}

// CompletionParams for completions
type CompletionParams struct {
	TextDocumentPositionParams
}

// TextDocumentPositionParams base type
type TextDocumentPositionParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
}

// Hover result
type Hover struct {
	Contents any `json:"contents"`
}

// MarkupContent for hover
type MarkupContent struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// MarkedString for hover
type MarkedString struct {
	Language string `json:"language"`
	Value    string `json:"value"`
}

// DocumentSymbol for hierarchical symbols
type DocumentSymbol struct {
	Name           string            `json:"name"`
	Detail         string            `json:"detail,omitempty"`
	Kind           SymbolKind        `json:"kind"`
	Range          Range             `json:"range"`
	SelectionRange Range             `json:"selectionRange"`
	Children       []DocumentSymbol  `json:"children,omitempty"`
}

// SymbolInformation for flat symbols
type SymbolInformation struct {
	Name     string   `json:"name"`
	Kind     SymbolKind `json:"kind"`
	Location Location `json:"location"`
}

// SymbolKind enum
type SymbolKind uint

const (
	SymbolKindFile          SymbolKind = 1
	SymbolKindModule        SymbolKind = 2
	SymbolKindNamespace     SymbolKind = 3
	SymbolKindPackage       SymbolKind = 4
	SymbolKindClass         SymbolKind = 5
	SymbolKindMethod        SymbolKind = 6
	SymbolKindProperty      SymbolKind = 7
	SymbolKindField         SymbolKind = 8
	SymbolKindConstructor   SymbolKind = 9
	SymbolKindEnum          SymbolKind = 10
	SymbolKindInterface     SymbolKind = 11
	SymbolKindFunction      SymbolKind = 12
	SymbolKindVariable      SymbolKind = 13
	SymbolKindConstant      SymbolKind = 14
	SymbolKindString        SymbolKind = 15
	SymbolKindNumber        SymbolKind = 16
	SymbolKindBoolean       SymbolKind = 17
	SymbolKindArray         SymbolKind = 18
	SymbolKindObject        SymbolKind = 19
	SymbolKindKey           SymbolKind = 20
	SymbolKindNull          SymbolKind = 21
	SymbolKindEnumMember    SymbolKind = 22
	SymbolKindStruct        SymbolKind = 23
	SymbolKindEvent         SymbolKind = 24
	SymbolKindOperator      SymbolKind = 25
	SymbolKindTypeParameter SymbolKind = 26
)

// CompletionList for completions
type CompletionList struct {
	IsIncomplete bool              `json:"isIncomplete"`
	Items        []CompletionItem  `json:"items"`
}

// CompletionItem for completions (LSP protocol)
type CompletionItem struct {
	Label         string `json:"label"`
	Kind          CompletionItemKind `json:"kind,omitempty"`
	Detail        string `json:"detail,omitempty"`
	Documentation any    `json:"documentation,omitempty"`
	SortText      string `json:"sortText,omitempty"`
}

// CompletionItemResult is the user-facing completion result
type CompletionItemResult struct {
	Label         string `json:"label"`
	Kind          string `json:"kind,omitempty"`
	Detail        string `json:"detail,omitempty"`
	Documentation string `json:"documentation,omitempty"`
	SortText      string `json:"sort_text,omitempty"`
}

// CompletionItemKind enum
type CompletionItemKind uint

const (
	CompletionItemKindText          CompletionItemKind = 1
	CompletionItemKindMethod        CompletionItemKind = 2
	CompletionItemKindFunction      CompletionItemKind = 3
	CompletionItemKindConstructor   CompletionItemKind = 4
	CompletionItemKindField         CompletionItemKind = 5
	CompletionItemKindVariable      CompletionItemKind = 6
	CompletionItemKindClass         CompletionItemKind = 7
	CompletionItemKindInterface     CompletionItemKind = 8
	CompletionItemKindModule        CompletionItemKind = 9
	CompletionItemKindProperty      CompletionItemKind = 10
	CompletionItemKindUnit          CompletionItemKind = 11
	CompletionItemKindValue         CompletionItemKind = 12
	CompletionItemKindEnum          CompletionItemKind = 13
	CompletionItemKindKeyword       CompletionItemKind = 14
	CompletionItemKindSnippet       CompletionItemKind = 15
	CompletionItemKindColor         CompletionItemKind = 16
	CompletionItemKindFile          CompletionItemKind = 17
	CompletionItemKindReference     CompletionItemKind = 18
	CompletionItemKindFolder        CompletionItemKind = 19
	CompletionItemKindEnumMember    CompletionItemKind = 20
	CompletionItemKindConstant      CompletionItemKind = 21
	CompletionItemKindStruct        CompletionItemKind = 22
	CompletionItemKindEvent         CompletionItemKind = 23
	CompletionItemKindOperator      CompletionItemKind = 24
	CompletionItemKindTypeParameter CompletionItemKind = 25
)

// ============== Client Implementation ==============

// Client manages LSP server communication
type Client struct {
	mu           sync.Mutex
	config       *ServerConfig
	cmd          *exec.Cmd
	stdin        io.WriteCloser
	stdout       *bufio.Reader
	requestID    int64
	capabilities *ServerCapabilities
	initialized  bool
	documents    map[string]*DocumentInfo
}

// DocumentInfo tracks document state
type DocumentInfo struct {
	URI     string
	Version int32
	Text    string
}

// NewClient creates a new LSP client
func NewClient(config *ServerConfig) *Client {
	return &Client{
		config:    config,
		documents: make(map[string]*DocumentInfo),
		requestID: 0,
	}
}

// Start launches the LSP server process
func (c *Client) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.config.Command == "" {
		return fmt.Errorf("no command specified for LSP server")
	}

	cmd := exec.CommandContext(ctx, c.config.Command, c.config.Args...)
	if len(c.config.Env) > 0 {
		cmd.Env = append(cmd.Environ(), c.config.Env...)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	c.cmd = cmd
	c.stdin = stdin
	c.stdout = bufio.NewReader(stdout)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start LSP server: %w", err)
	}

	// Initialize the server
	return c.initialize(ctx)
}

// Stop stops the LSP server
func (c *Client) Stop(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cmd != nil {
		c.sendNotification("exit", nil)
		c.cmd.Process.Kill()
	}

	c.initialized = false
	return nil
}

// initialize sends the initialize request
func (c *Client) initialize(ctx context.Context) error {
	rootURI := c.config.RootURI
	if rootURI == "" {
		rootURI = "file://" + filepath.ToSlash(c.config.RootURI)
	}

	params := InitializeParams{
		ProcessID: int32(os.Getpid()),
		ClientInfo: &ClientInfo{
			Name:    "aztec",
			Version: "7.0.0",
		},
		RootURI: rootURI,
		Capabilities: map[string]any{
			"textDocument": map[string]any{
				"definition": map[string]any{
					"linkSupport": true,
				},
				"references": map[string]any{},
				"hover": map[string]any{
					"contentFormat": []string{"plaintext"},
				},
				"completion": map[string]any{
					"completionItem": map[string]any{
						"snippetSupport": false,
					},
				},
				"documentSymbol": map[string]any{
					"hierarchicalDocumentSymbolSupport": true,
				},
			},
		},
	}

	result, err := c.sendRequest(ctx, "initialize", params)
	if err != nil {
		return fmt.Errorf("initialize failed: %w", err)
	}

	// Parse capabilities
	data, _ := json.Marshal(result)
	c.capabilities = &ServerCapabilities{}
	json.Unmarshal(data, c.capabilities)

	// Send initialized notification
	c.sendNotification("initialized", nil)
	c.initialized = true

	return nil
}

// OpenDocument opens a document in the LSP server
func (c *Client) OpenDocument(ctx context.Context, uri string, text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.initialized {
		return fmt.Errorf("LSP server not initialized")
	}

	doc := &DocumentInfo{
		URI:     uri,
		Version: 1,
		Text:    text,
	}
	c.documents[uri] = doc

	params := map[string]any{
		"textDocument": TextDocumentItem{
			URI:     uri,
			Version: doc.Version,
			Text:    text,
		},
	}

	c.sendNotification("textDocument/didOpen", params)
	return nil
}

// UpdateDocument sends document changes
func (c *Client) UpdateDocument(ctx context.Context, uri string, text string) error {
	c.mu.Lock()
	doc, ok := c.documents[uri]
	if !ok {
		c.mu.Unlock()
		return c.OpenDocument(ctx, uri, text)
	}
	doc.Version++
	doc.Text = text
	c.mu.Unlock()

	params := DidChangeTextDocumentParams{
		TextDocument: VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: TextDocumentIdentifier{
				URI: uri,
			},
			Version: doc.Version,
		},
		ContentChanges: []TextDocumentContentChangeEvent{
			{Text: &text},
		},
	}

	c.sendNotification("textDocument/didChange", params)
	return nil
}

// CloseDocument closes a document
func (c *Client) CloseDocument(ctx context.Context, uri string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.documents, uri)

	params := DidCloseTextDocumentParams{
		TextDocument: TextDocumentIdentifier{
			URI: uri,
		},
	}

	c.sendNotification("textDocument/didClose", params)
	return nil
}

// GoToDefinition finds the definition location
func (c *Client) GoToDefinition(ctx context.Context, uri string, line, col int) (*LocationResult, error) {
	params := DefinitionParams{
		TextDocumentPositionParams: TextDocumentPositionParams{
			TextDocument: TextDocumentIdentifier{
				URI: uri,
			},
			Position: Position{
				Line:      uint(line),
				Character: uint(col),
			},
		},
	}

	result, err := c.sendRequest(ctx, "textDocument/definition", params)
	if err != nil {
		return nil, err
	}

	return parseLocationResult(result)
}

// FindReferences finds all references to a symbol
func (c *Client) FindReferences(ctx context.Context, uri string, line, col int, includeDeclaration bool) ([]Location, error) {
	params := ReferenceParams{
		TextDocumentPositionParams: TextDocumentPositionParams{
			TextDocument: TextDocumentIdentifier{
				URI: uri,
			},
			Position: Position{
				Line:      uint(line),
				Character: uint(col),
			},
		},
		Context: ReferenceContext{
			IncludeDeclaration: includeDeclaration,
		},
	}

	result, err := c.sendRequest(ctx, "textDocument/references", params)
	if err != nil {
		return nil, err
	}

	return parseLocations(result)
}

// GetHover gets hover information for a symbol
func (c *Client) GetHover(ctx context.Context, uri string, line, col int) (*HoverResult, error) {
	params := HoverParams{
		TextDocumentPositionParams: TextDocumentPositionParams{
			TextDocument: TextDocumentIdentifier{
				URI: uri,
			},
			Position: Position{
				Line:      uint(line),
				Character: uint(col),
			},
		},
	}

	result, err := c.sendRequest(ctx, "textDocument/hover", params)
	if err != nil {
		return nil, err
	}

	return parseHoverResult(result)
}

// GetDocumentSymbols gets symbols in a document
func (c *Client) GetDocumentSymbols(ctx context.Context, uri string) ([]SymbolInfo, error) {
	params := DocumentSymbolParams{
		TextDocument: TextDocumentIdentifier{
			URI: uri,
		},
	}

	result, err := c.sendRequest(ctx, "textDocument/documentSymbol", params)
	if err != nil {
		return nil, err
	}

	return parseSymbols(result)
}

// GetDiagnostics gets diagnostics for a document
func (c *Client) GetDiagnostics(ctx context.Context, uri string) ([]Diagnostic, error) {
	return nil, nil
}

// GetCompletion gets completions at a position
func (c *Client) GetCompletion(ctx context.Context, uri string, line, col int) ([]CompletionItemResult, error) {
	params := CompletionParams{
		TextDocumentPositionParams: TextDocumentPositionParams{
			TextDocument: TextDocumentIdentifier{
				URI: uri,
			},
			Position: Position{
				Line:      uint(line),
				Character: uint(col),
			},
		},
	}

	result, err := c.sendRequest(ctx, "textDocument/completion", params)
	if err != nil {
		return nil, err
	}

	return parseCompletions(result)
}

// ============== Result Types ==============

// LocationResult is the result of a location query
type LocationResult struct {
	Locations []Location `json:"locations"`
}

// HoverResult is the result of a hover query
type HoverResult struct {
	Content string `json:"content"`
	Kind    string `json:"kind,omitempty"`
}

// SymbolInfo represents a symbol in a document
type SymbolInfo struct {
	Name           string       `json:"name"`
	Kind           string       `json:"kind"`
	Range          *Range       `json:"range"`
	SelectionRange *Range       `json:"selection_range"`
	Children       []SymbolInfo `json:"children,omitempty"`
}

// Diagnostic represents a diagnostic message
type Diagnostic struct {
	Severity string `json:"severity"`
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	Message  string `json:"message"`
	Source   string `json:"source,omitempty"`
	Code     string `json:"code,omitempty"`
}

// ============== JSON-RPC Types ==============

// JSONRPCRequest for LSP requests
type JSONRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// JSONRPCNotification for LSP notifications
type JSONRPCNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// JSONRPCResponse for LSP responses
type JSONRPCResponse struct {
	JSONRPC string  `json:"jsonrpc"`
	ID      *int64  `json:"id,omitempty"`
	Result  any     `json:"result,omitempty"`
	Error   *LSPError `json:"error,omitempty"`
}

// LSPError represents an LSP error
type LSPError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ============== Helper Functions ==============

func (c *Client) sendRequest(ctx context.Context, method string, params any) (any, error) {
	c.requestID++
	id := c.requestID

	request := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	data, _ := json.Marshal(request)
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(data))

	_, err := c.stdin.Write([]byte(header))
	if err != nil {
		return nil, err
	}

	_, err = c.stdin.Write(data)
	if err != nil {
		return nil, err
	}

	return c.readResponse(ctx, id)
}

func (c *Client) sendNotification(method string, params any) error {
	notification := JSONRPCNotification{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}

	data, _ := json.Marshal(notification)
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(data))

	_, err := c.stdin.Write([]byte(header))
	if err != nil {
		return err
	}

	_, err = c.stdin.Write(data)
	if err != nil {
		return err
	}

	return nil
}

func (c *Client) readResponse(ctx context.Context, requestID int64) (any, error) {
	line, err := c.stdout.ReadString('\r')
	if err != nil {
		return nil, err
	}

	if !strings.HasPrefix(line, "Content-Length: ") {
		return nil, fmt.Errorf("invalid LSP response header")
	}

	lengthStr := strings.TrimSpace(strings.TrimPrefix(line, "Content-Length: "))
	length, err := strconv.Atoi(lengthStr)
	if err != nil {
		return nil, err
	}

	c.stdout.ReadBytes('\r')
	c.stdout.ReadBytes('\n')

	body := make([]byte, length)
	_, err = io.ReadFull(c.stdout, body)
	if err != nil {
		return nil, err
	}

	var response JSONRPCResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}

	if response.Error != nil {
		return nil, fmt.Errorf("LSP error %d: %s", response.Error.Code, response.Error.Message)
	}

	return response.Result, nil
}

// ============== Parse Helpers ==============

func parseLocationResult(result any) (*LocationResult, error) {
	locations, err := parseLocations(result)
	if err != nil {
		return nil, err
	}
	return &LocationResult{Locations: locations}, nil
}

func parseLocations(result any) ([]Location, error) {
	var locations []Location

	data, _ := json.Marshal(result)

	var singleLoc Location
	if err := json.Unmarshal(data, &singleLoc); err == nil {
		return []Location{singleLoc}, nil
	}

	var locs []Location
	if err := json.Unmarshal(data, &locs); err != nil {
		var links []LocationLink
		if err := json.Unmarshal(data, &links); err == nil {
			for _, link := range links {
				loc := Location{
					URI:   link.TargetURI,
					Range: link.TargetSelectionRange,
				}
				locations = append(locations, loc)
			}
			return locations, nil
		}
		return nil, fmt.Errorf("failed to parse locations")
	}

	return locs, nil
}

func parseHoverResult(result any) (*HoverResult, error) {
	data, _ := json.Marshal(result)

	var hover Hover
	if err := json.Unmarshal(data, &hover); err != nil {
		return nil, err
	}

	hr := &HoverResult{}

	switch v := hover.Contents.(type) {
	case MarkupContent:
		hr.Content = v.Value
		hr.Kind = v.Kind
	case MarkedString:
		hr.Content = v.Value
		if v.Language != "" {
			hr.Content = fmt.Sprintf("```%s\n%s\n```", v.Language, v.Value)
		}
	case []MarkedString:
		var sb strings.Builder
		for _, ms := range v {
			if ms.Language != "" {
				sb.WriteString(fmt.Sprintf("```%s\n%s\n```\n", ms.Language, ms.Value))
			} else {
				sb.WriteString(ms.Value + "\n")
			}
		}
		hr.Content = sb.String()
	case map[string]any:
		if val, ok := v["value"].(string); ok {
			hr.Content = val
		}
	}

	return hr, nil
}

func parseSymbols(result any) ([]SymbolInfo, error) {
	data, _ := json.Marshal(result)

	var docSymbols []DocumentSymbol
	if err := json.Unmarshal(data, &docSymbols); err == nil {
		return convertDocumentSymbols(docSymbols), nil
	}

	var symbols []SymbolInformation
	if err := json.Unmarshal(data, &symbols); err == nil {
		return convertSymbolInformations(symbols), nil
	}

	return nil, fmt.Errorf("failed to parse symbols")
}

func convertDocumentSymbols(symbols []DocumentSymbol) []SymbolInfo {
	result := make([]SymbolInfo, 0, len(symbols))
	for _, sym := range symbols {
		si := SymbolInfo{
			Name: sym.Name,
			Kind: symbolKindToString(sym.Kind),
			Range: &Range{
				Start: sym.Range.Start,
				End:   sym.Range.End,
			},
			SelectionRange: &Range{
				Start: sym.SelectionRange.Start,
				End:   sym.SelectionRange.End,
			},
		}
		if len(sym.Children) > 0 {
			si.Children = convertDocumentSymbols(sym.Children)
		}
		result = append(result, si)
	}
	return result
}

func convertSymbolInformations(symbols []SymbolInformation) []SymbolInfo {
	result := make([]SymbolInfo, 0, len(symbols))
	for _, sym := range symbols {
		result = append(result, SymbolInfo{
			Name: sym.Name,
			Kind: symbolKindToString(sym.Kind),
			Range: &Range{
				Start: sym.Location.Range.Start,
				End:   sym.Location.Range.End,
			},
		})
	}
	return result
}

func symbolKindToString(kind SymbolKind) string {
	switch kind {
	case SymbolKindFile:
		return "file"
	case SymbolKindModule:
		return "module"
	case SymbolKindNamespace:
		return "namespace"
	case SymbolKindPackage:
		return "package"
	case SymbolKindClass:
		return "class"
	case SymbolKindMethod:
		return "method"
	case SymbolKindProperty:
		return "property"
	case SymbolKindField:
		return "field"
	case SymbolKindConstructor:
		return "constructor"
	case SymbolKindEnum:
		return "enum"
	case SymbolKindInterface:
		return "interface"
	case SymbolKindFunction:
		return "function"
	case SymbolKindVariable:
		return "variable"
	case SymbolKindConstant:
		return "constant"
	case SymbolKindString:
		return "string"
	case SymbolKindNumber:
		return "number"
	case SymbolKindBoolean:
		return "boolean"
	case SymbolKindArray:
		return "array"
	default:
		return "unknown"
	}
}

func parseCompletions(result any) ([]CompletionItemResult, error) {
	data, _ := json.Marshal(result)

	var completionList CompletionList
	if err := json.Unmarshal(data, &completionList); err == nil {
		return convertCompletionItems(completionList.Items), nil
	}

	var items []CompletionItem
	if err := json.Unmarshal(data, &items); err == nil {
		return convertCompletionItems(items), nil
	}

	return nil, fmt.Errorf("failed to parse completions")
}

func convertCompletionItems(items []CompletionItem) []CompletionItemResult {
	result := make([]CompletionItemResult, 0, len(items))
	for _, item := range items {
		doc := ""
		switch v := item.Documentation.(type) {
		case string:
			doc = v
		case MarkupContent:
			doc = v.Value
		}

		result = append(result, CompletionItemResult{
			Label:         item.Label,
			Kind:          completionKindToString(item.Kind),
			Detail:        item.Detail,
			Documentation: doc,
			SortText:      item.SortText,
		})
	}
	return result
}

func completionKindToString(kind CompletionItemKind) string {
	switch kind {
	case CompletionItemKindText:
		return "text"
	case CompletionItemKindMethod:
		return "method"
	case CompletionItemKindFunction:
		return "function"
	case CompletionItemKindConstructor:
		return "constructor"
	case CompletionItemKindField:
		return "field"
	case CompletionItemKindVariable:
		return "variable"
	case CompletionItemKindClass:
		return "class"
	case CompletionItemKindInterface:
		return "interface"
	case CompletionItemKindModule:
		return "module"
	case CompletionItemKindProperty:
		return "property"
	case CompletionItemKindUnit:
		return "unit"
	case CompletionItemKindValue:
		return "value"
	case CompletionItemKindEnum:
		return "enum"
	case CompletionItemKindKeyword:
		return "keyword"
	case CompletionItemKindSnippet:
		return "snippet"
	case CompletionItemKindColor:
		return "color"
	case CompletionItemKindFile:
		return "file"
	case CompletionItemKindReference:
		return "reference"
	case CompletionItemKindFolder:
		return "folder"
	case CompletionItemKindEnumMember:
		return "enum_member"
	case CompletionItemKindConstant:
		return "constant"
	case CompletionItemKindStruct:
		return "struct"
	case CompletionItemKindEvent:
		return "event"
	case CompletionItemKindOperator:
		return "operator"
	case CompletionItemKindTypeParameter:
		return "type_parameter"
	default:
		return "text"
	}
}
