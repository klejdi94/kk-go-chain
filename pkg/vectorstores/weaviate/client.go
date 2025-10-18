package weaviate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/vectorstores"
)

type Client struct {
	baseURL    string
	apiKey     string
	className  string
	httpClient *http.Client
	timeout    time.Duration
}

type Config struct {
	URL        string
	APIKey     string
	ClassName  string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type WeaviateObject struct {
	Class      string                 `json:"class"`
	ID         string                 `json:"id,omitempty"`
	Properties map[string]interface{} `json:"properties"`
	Vector     []float32              `json:"vector,omitempty"`
}

type WeaviateBatchRequest struct {
	Objects []WeaviateObject `json:"objects"`
}

type WeaviateSearchRequest struct {
	Query string `json:"query"`
}

type WeaviateSearchResponse struct {
	Data struct {
		Get map[string][]WeaviateSearchResult `json:"Get"`
	} `json:"data"`
}

type WeaviateSearchResult struct {
	ID         string                 `json:"id"`
	Properties map[string]interface{} `json:"properties"`
	Additional struct {
		Distance *float64  `json:"distance,omitempty"`
		Vector   []float32 `json:"vector,omitempty"`
	} `json:"_additional"`
}

type WeaviateSchema struct {
	Class      string             `json:"class"`
	Properties []WeaviateProperty `json:"properties"`
	Vectorizer string             `json:"vectorizer,omitempty"`
}

type WeaviateProperty struct {
	Name     string   `json:"name"`
	DataType []string `json:"dataType"`
}

func New(config Config) *Client {
	if config.ClassName == "" {
		config.ClassName = "Document"
	}
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{
			Timeout: config.Timeout,
		}
	}

	return &Client{
		baseURL:    strings.TrimSuffix(config.URL, "/"),
		apiKey:     config.APIKey,
		className:  config.ClassName,
		httpClient: config.HTTPClient,
		timeout:    config.Timeout,
	}
}

func (c *Client) Upsert(ctx context.Context, documents []vectorstores.Document, opts ...vectorstores.UpsertOption) error {
	if len(documents) == 0 {
		return nil
	}

	options := vectorstores.ApplyUpsertOptions(opts...)

	// Convert documents to Weaviate objects
	objects := make([]WeaviateObject, len(documents))
	for i, doc := range documents {
		properties := map[string]interface{}{
			"content": doc.Content,
		}

		// Add metadata as properties
		for k, v := range doc.Metadata {
			properties[k] = v
		}

		// Add namespace metadata if specified
		if options.Namespace != "" {
			properties["namespace"] = options.Namespace
		}

		objects[i] = WeaviateObject{
			Class:      c.className,
			ID:         doc.ID,
			Properties: properties,
			Vector:     doc.Vector,
		}
	}

	// Create batch request
	batchReq := WeaviateBatchRequest{
		Objects: objects,
	}

	// Make request
	_, err := c.makeRequest(ctx, "POST", "/v1/batch/objects", batchReq)
	if err != nil {
		return fmt.Errorf("failed to upsert documents: %w", err)
	}

	return nil
}

func (c *Client) Query(ctx context.Context, vector []float32, opts ...vectorstores.QueryOption) (vectorstores.QueryResult, error) {
	startTime := time.Now()
	options := vectorstores.ApplyQueryOptions(opts...)

	// Build GraphQL query
	query := c.buildGraphQLQuery(vector, options)

	// Make request
	resp, err := c.makeRequest(ctx, "POST", "/v1/graphql", map[string]string{"query": query})
	if err != nil {
		return vectorstores.QueryResult{}, fmt.Errorf("failed to query vectors: %w", err)
	}

	// Parse response
	var searchResp WeaviateSearchResponse
	if err := json.Unmarshal(resp, &searchResp); err != nil {
		return vectorstores.QueryResult{}, fmt.Errorf("failed to parse response: %w", err)
	}

	// Extract results
	var results []vectorstores.SearchResult
	if classResults, exists := searchResp.Data.Get[c.className]; exists {
		results = make([]vectorstores.SearchResult, len(classResults))
		for i, result := range classResults {
			score := 0.0
			if result.Additional.Distance != nil {
				// Convert distance to similarity score (1 - distance)
				score = 1.0 - *result.Additional.Distance
			}

			// Extract content
			content := ""
			if contentVal, exists := result.Properties["content"]; exists {
				if contentStr, ok := contentVal.(string); ok {
					content = contentStr
				}
			}

			// Remove content from metadata to avoid duplication
			metadata := make(map[string]any)
			for k, v := range result.Properties {
				if k != "content" {
					metadata[k] = v
				}
			}

			results[i] = vectorstores.SearchResult{
				ID:       result.ID,
				Score:    score,
				Content:  content,
				Metadata: metadata,
			}

			if options.IncludeVectors && result.Additional.Vector != nil {
				results[i].Vector = result.Additional.Vector
			}
		}
	}

	return vectorstores.QueryResult{
		Results:  results,
		Duration: time.Since(startTime),
	}, nil
}

func (c *Client) QueryByText(ctx context.Context, text string, opts ...vectorstores.QueryOption) (vectorstores.QueryResult, error) {
	// This would require an embedder to convert text to vector
	// For now, return an error indicating this feature needs an embedder
	return vectorstores.QueryResult{}, fmt.Errorf("QueryByText requires an embedder integration")
}

func (c *Client) Delete(ctx context.Context, ids []string, opts ...vectorstores.UpsertOption) error {
	options := vectorstores.ApplyUpsertOptions(opts...)

	for _, id := range ids {
		path := fmt.Sprintf("/v1/objects/%s/%s", c.className, id)

		// Add namespace filter if specified
		if options.Namespace != "" {
			path += fmt.Sprintf("?where={\"path\":[\"namespace\"],\"operator\":\"Equal\",\"valueText\":\"%s\"}", options.Namespace)
		}

		_, err := c.makeRequest(ctx, "DELETE", path, nil)
		if err != nil {
			return fmt.Errorf("failed to delete document %s: %w", id, err)
		}
	}

	return nil
}

func (c *Client) GetByID(ctx context.Context, ids []string, opts ...vectorstores.QueryOption) ([]vectorstores.Document, error) {
	options := vectorstores.ApplyQueryOptions(opts...)
	documents := make([]vectorstores.Document, 0, len(ids))

	for _, id := range ids {
		path := fmt.Sprintf("/v1/objects/%s/%s", c.className, id)

		resp, err := c.makeRequest(ctx, "GET", path, nil)
		if err != nil {
			continue // Skip missing documents
		}

		var obj WeaviateObject
		if err := json.Unmarshal(resp, &obj); err != nil {
			continue
		}

		// Extract content
		content := ""
		if contentVal, exists := obj.Properties["content"]; exists {
			if contentStr, ok := contentVal.(string); ok {
				content = contentStr
			}
		}

		// Extract metadata
		metadata := make(map[string]any)
		for k, v := range obj.Properties {
			if k != "content" {
				metadata[k] = v
			}
		}

		doc := vectorstores.Document{
			ID:       obj.ID,
			Content:  content,
			Metadata: metadata,
		}

		if options.IncludeVectors && obj.Vector != nil {
			doc.Vector = obj.Vector
		}

		documents = append(documents, doc)
	}

	return documents, nil
}

func (c *Client) ListCollections(ctx context.Context) ([]string, error) {
	resp, err := c.makeRequest(ctx, "GET", "/v1/schema", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list collections: %w", err)
	}

	var schema struct {
		Classes []struct {
			Class string `json:"class"`
		} `json:"classes"`
	}

	if err := json.Unmarshal(resp, &schema); err != nil {
		return nil, fmt.Errorf("failed to parse schema: %w", err)
	}

	collections := make([]string, len(schema.Classes))
	for i, class := range schema.Classes {
		collections[i] = class.Class
	}

	return collections, nil
}

func (c *Client) CreateCollection(ctx context.Context, name string, dimension int, metadata map[string]any) error {
	schema := WeaviateSchema{
		Class: name,
		Properties: []WeaviateProperty{
			{Name: "content", DataType: []string{"text"}},
		},
		Vectorizer: "none", // We'll provide vectors manually
	}

	// Add metadata properties
	for key := range metadata {
		schema.Properties = append(schema.Properties, WeaviateProperty{
			Name:     key,
			DataType: []string{"text"}, // Default to text, could be made configurable
		})
	}

	_, err := c.makeRequest(ctx, "POST", "/v1/schema", schema)
	if err != nil {
		return fmt.Errorf("failed to create collection: %w", err)
	}

	return nil
}

func (c *Client) DeleteCollection(ctx context.Context, name string) error {
	path := fmt.Sprintf("/v1/schema/%s", name)
	_, err := c.makeRequest(ctx, "DELETE", path, nil)
	if err != nil {
		return fmt.Errorf("failed to delete collection: %w", err)
	}

	return nil
}

func (c *Client) GetProvider() string {
	return "weaviate"
}

func (c *Client) Close() error {
	// Nothing to clean up for HTTP client
	return nil
}

func (c *Client) makeRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		jsonData, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewBuffer(jsonData)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// buildGraphQLQuery builds a GraphQL query for vector search
func (c *Client) buildGraphQLQuery(vector []float32, options *vectorstores.QueryOptions) string {
	// Convert vector to string representation
	vectorStr := "["
	for i, v := range vector {
		if i > 0 {
			vectorStr += ","
		}
		vectorStr += fmt.Sprintf("%f", v)
	}
	vectorStr += "]"

	// Build additional fields
	additionalFields := "_additional { distance"
	if options.IncludeVectors {
		additionalFields += " vector"
	}
	additionalFields += " }"

	// Build where clause for namespace filtering
	whereClause := ""
	if options.Namespace != "" {
		whereClause = fmt.Sprintf(`where: {path: ["namespace"], operator: Equal, valueText: "%s"}`, options.Namespace)
	}

	// Build metadata filter
	if len(options.MetadataFilter) > 0 {
		// This is a simplified implementation - real implementation would need more complex where clause building
		for key, value := range options.MetadataFilter {
			if whereClause != "" {
				whereClause += " AND "
			} else {
				whereClause = "where: {"
			}
			whereClause += fmt.Sprintf(`path: ["%s"], operator: Equal, valueText: "%v"`, key, value)
		}
		if whereClause != "" {
			whereClause += "}"
		}
	}

	query := fmt.Sprintf(`{
		Get {
			%s(
				nearVector: {vector: %s}
				limit: %d
				%s
			) {
				id
				content
				%s
			}
		}
	}`, c.className, vectorStr, options.TopK, whereClause, additionalFields)

	return query
}
