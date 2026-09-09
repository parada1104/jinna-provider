package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/parada1104/jinna-provider/internal/openproject"
)

// identifier accepts the string and integer forms used by OpenProject APIv3
// identifiers. It is intentionally not an arbitrary JSON value: the registry
// never accepts a caller-supplied URL, method, body, file, shell, or token.
type identifier string

func (id *identifier) UnmarshalJSON(data []byte) error {
	if id == nil {
		return errors.New("identifier cannot be nil")
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("identifier must be a string or integer: %w", err)
	}
	switch typed := value.(type) {
	case string:
		*id = identifier(typed)
		return nil
	case json.Number:
		if !isInteger(string(typed)) {
			return fmt.Errorf("identifier must be an integer: %q", typed)
		}
		*id = identifier(typed)
		return nil
	default:
		return fmt.Errorf("identifier must be a string or integer, got %T", value)
	}
}

func isInteger(value string) bool {
	if value == "" {
		return false
	}
	if value[0] == '-' {
		value = value[1:]
	}
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func (id identifier) value(name string) (string, error) {
	value := strings.TrimSpace(string(id))
	if value == "" {
		return "", fmt.Errorf("%s must not be empty", name)
	}
	return value, nil
}

type paginationInput struct {
	PageSize *int `json:"page_size,omitempty" jsonschema:"number of items to request"`
	Offset   *int `json:"offset,omitempty" jsonschema:"one-based collection offset"`
}

type projectsListInput struct{ paginationInput }
type statusesListInput struct{}
type typesListInput struct {
	ProjectID identifier `json:"project_id" jsonschema:"project identifier"`
}
type usersListInput struct {
	ProjectID identifier `json:"project_id" jsonschema:"project or workspace identifier"`
}
type queriesListInput struct {
	ProjectID *identifier `json:"project_id,omitempty" jsonschema:"optional project identifier"`
	paginationInput
}
type queryGetInput struct {
	QueryID identifier `json:"query_id" jsonschema:"saved query identifier"`
}
type queryDefaultInput struct {
	ProjectID *identifier `json:"project_id,omitempty" jsonschema:"optional project identifier"`
}
type categoriesListInput struct {
	ProjectID identifier `json:"project_id" jsonschema:"project identifier"`
}
type versionsListInput struct {
	ProjectID identifier `json:"project_id" jsonschema:"project identifier"`
}
type filtersInput struct {
	Filters []map[string]any `json:"filters,omitempty" jsonschema:"OpenProject JSON filter array"`
}
type workPackagesListInput struct {
	ProjectID identifier `json:"project_id" jsonschema:"project identifier"`
	filtersInput
	paginationInput
}
type workPackageIDInput struct {
	WorkPackageID identifier `json:"work_package_id" jsonschema:"work package identifier"`
}
type workPackageCollectionInput struct {
	workPackageIDInput
	paginationInput
}
type revisionGetInput struct {
	RevisionID identifier `json:"revision_id" jsonschema:"revision identifier"`
}
type timeEntriesListInput struct {
	filtersInput
	paginationInput
}
type timeEntryGetInput struct {
	TimeEntryID identifier `json:"time_entry_id" jsonschema:"time entry identifier"`
}
type membershipsListInput struct {
	ProjectID *identifier `json:"project_id,omitempty" jsonschema:"optional project identifier"`
	paginationInput
}
type renderMarkdownInput struct {
	Text string `json:"text" jsonschema:"markdown source text"`
}

// inputSchema derives the SDK schema from the typed input and widens only
// identifier fields to the documented string-or-integer representation.
// Struct-derived schemas reject undeclared properties by default.
func inputSchema[T any](identifierFields ...string) *jsonschema.Schema {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		panic(fmt.Sprintf("mcp input schema: %v", err))
	}
	for _, field := range identifierFields {
		property, ok := schema.Properties[field]
		if !ok {
			panic(fmt.Sprintf("mcp input schema: missing identifier field %q", field))
		}
		property.Type = ""
		property.Types = []string{"string", "integer"}
	}
	return schema
}

func readOnlyTool(name, description string) *sdk.Tool {
	return &sdk.Tool{
		Name:        name,
		Description: description,
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
	}
}

func registerReadTools(server *Server) {
	sdk.AddTool(server.sdkServer, readOnlyTool("projects_list", "List one page of OpenProject projects."), server.projectsList)
	sdk.AddTool(server.sdkServer, readOnlyTool("statuses_list", "List OpenProject statuses."), server.statusesList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "types_list",
		Description: "List types available for a project.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[typesListInput]("project_id"),
	}, server.typesList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "users_list",
		Description: "List users available for a project or workspace.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[usersListInput]("project_id"),
	}, server.usersList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "queries_list",
		Description: "List one page of global or project-scoped saved queries.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[queriesListInput]("project_id"),
	}, server.queriesList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "query_get",
		Description: "Get a saved query by identifier.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[queryGetInput]("query_id"),
	}, server.queryGet)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "query_default",
		Description: "Get the global or project-scoped default query.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[queryDefaultInput]("project_id"),
	}, server.queryDefault)
	sdk.AddTool(server.sdkServer, readOnlyTool("priorities_list", "List OpenProject priorities."), server.prioritiesList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "categories_list",
		Description: "List categories for a project.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[categoriesListInput]("project_id"),
	}, server.categoriesList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "versions_list",
		Description: "List versions for a project.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[versionsListInput]("project_id"),
	}, server.versionsList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_packages_list",
		Description: "List one page of work packages for a project, optionally filtered.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackagesListInput]("project_id"),
	}, server.workPackagesList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_get",
		Description: "Get a work package by identifier.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageIDInput]("work_package_id"),
	}, server.workPackageGet)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_activities",
		Description: "List one page of activities for a work package.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageCollectionInput]("work_package_id"),
	}, server.workPackageActivities)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_available_projects",
		Description: "List projects available to a work package.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageCollectionInput]("work_package_id"),
	}, server.workPackageAvailableProjects)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_relation_candidates",
		Description: "List work packages available as relation targets.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageCollectionInput]("work_package_id"),
	}, server.workPackageRelationCandidates)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_available_watchers",
		Description: "List users available as work package watchers.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageCollectionInput]("work_package_id"),
	}, server.workPackageAvailableWatchers)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_revisions",
		Description: "List one page of revisions for a work package.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageCollectionInput]("work_package_id"),
	}, server.workPackageRevisions)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "revision_get",
		Description: "Get a revision by identifier.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[revisionGetInput]("revision_id"),
	}, server.revisionGet)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_watchers_list",
		Description: "List watchers for a work package.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageIDInput]("work_package_id"),
	}, server.workPackageWatchersList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "work_package_relations_list",
		Description: "List relations for a work package.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[workPackageIDInput]("work_package_id"),
	}, server.workPackageRelationsList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "time_entries_list",
		Description: "List one page of time entries, optionally filtered.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[timeEntriesListInput](),
	}, server.timeEntriesList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "time_entry_get",
		Description: "Get a time entry by identifier.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[timeEntryGetInput]("time_entry_id"),
	}, server.timeEntryGet)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "memberships_list",
		Description: "List one page of memberships, optionally scoped to a project.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: inputSchema[membershipsListInput]("project_id"),
	}, server.membershipsList)
	sdk.AddTool(server.sdkServer, &sdk.Tool{
		Name:        "render_markdown",
		Description: "Render markdown through OpenProject and return the raw response.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
	}, server.renderMarkdown)
}

func (s *Server) toolClient() (*openproject.Client, error) {
	if s == nil || s.sdkServer == nil {
		return nil, errors.New("mcp server is not initialized")
	}
	if s.client == nil {
		return nil, errors.New("mcp client is not configured")
	}
	return s.client, nil
}

func paginationArgs(input paginationInput, defaultPageSize int) []int {
	if input.PageSize == nil && input.Offset == nil {
		return nil
	}
	pageSize := defaultPageSize
	if input.PageSize != nil {
		pageSize = *input.PageSize
	}
	if input.Offset == nil {
		return []int{pageSize}
	}
	return []int{pageSize, *input.Offset}
}

func filtersValue(filters []map[string]any) any {
	if filters == nil {
		return nil
	}
	return filters
}

func (s *Server) projectsList(ctx context.Context, _ *sdk.CallToolRequest, input projectsListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListProjects(ctx, paginationArgs(input.paginationInput, 100)...)
	return nil, output, err
}

func (s *Server) statusesList(ctx context.Context, _ *sdk.CallToolRequest, _ statusesListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListStatuses(ctx)
	return nil, output, err
}

func (s *Server) typesList(ctx context.Context, _ *sdk.CallToolRequest, input typesListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	projectID, err := input.ProjectID.value("project_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListTypesForProject(ctx, projectID)
	return nil, output, err
}

func (s *Server) usersList(ctx context.Context, _ *sdk.CallToolRequest, input usersListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	projectID, err := input.ProjectID.value("project_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListAvailableAssignees(ctx, projectID)
	return nil, output, err
}

func (s *Server) queriesList(ctx context.Context, _ *sdk.CallToolRequest, input queriesListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	var projectID any
	if input.ProjectID != nil {
		value, valueErr := input.ProjectID.value("project_id")
		if valueErr != nil {
			return nil, nil, valueErr
		}
		projectID = value
	}
	output, err := client.ListQueries(ctx, projectID, paginationArgs(input.paginationInput, 50)...)
	return nil, output, err
}

func (s *Server) queryGet(ctx context.Context, _ *sdk.CallToolRequest, input queryGetInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	queryID, err := input.QueryID.value("query_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.GetQuery(ctx, queryID)
	return nil, output, err
}

func (s *Server) queryDefault(ctx context.Context, _ *sdk.CallToolRequest, input queryDefaultInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	var projectID any
	if input.ProjectID != nil {
		value, valueErr := input.ProjectID.value("project_id")
		if valueErr != nil {
			return nil, nil, valueErr
		}
		projectID = value
	}
	output, err := client.GetDefaultQuery(ctx, projectID)
	return nil, output, err
}

func (s *Server) prioritiesList(ctx context.Context, _ *sdk.CallToolRequest, _ struct{}) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListPriorities(ctx)
	return nil, output, err
}

func (s *Server) categoriesList(ctx context.Context, _ *sdk.CallToolRequest, input categoriesListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	projectID, err := input.ProjectID.value("project_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListCategoriesForProject(ctx, projectID)
	return nil, output, err
}

func (s *Server) versionsList(ctx context.Context, _ *sdk.CallToolRequest, input versionsListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	projectID, err := input.ProjectID.value("project_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListVersionsForProject(ctx, projectID)
	return nil, output, err
}

func (s *Server) workPackagesList(ctx context.Context, _ *sdk.CallToolRequest, input workPackagesListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	projectID, err := input.ProjectID.value("project_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackages(ctx, projectID, filtersValue(input.Filters), paginationArgs(input.paginationInput, 50)...)
	return nil, output, err
}

func (s *Server) workPackageGet(ctx context.Context, _ *sdk.CallToolRequest, input workPackageIDInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.GetWorkPackage(ctx, workPackageID)
	return nil, output, err
}

func (s *Server) workPackageActivities(ctx context.Context, _ *sdk.CallToolRequest, input workPackageCollectionInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackageActivities(ctx, workPackageID, paginationArgs(input.paginationInput, 30)...)
	return nil, output, err
}

func (s *Server) workPackageAvailableProjects(ctx context.Context, _ *sdk.CallToolRequest, input workPackageCollectionInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackageAvailableProjects(ctx, workPackageID, paginationArgs(input.paginationInput, 50)...)
	return nil, output, err
}

func (s *Server) workPackageRelationCandidates(ctx context.Context, _ *sdk.CallToolRequest, input workPackageCollectionInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackageAvailableRelationCandidates(ctx, workPackageID, paginationArgs(input.paginationInput, 50)...)
	return nil, output, err
}

func (s *Server) workPackageAvailableWatchers(ctx context.Context, _ *sdk.CallToolRequest, input workPackageCollectionInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackageAvailableWatchers(ctx, workPackageID, paginationArgs(input.paginationInput, 50)...)
	return nil, output, err
}

func (s *Server) workPackageRevisions(ctx context.Context, _ *sdk.CallToolRequest, input workPackageCollectionInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackageRevisions(ctx, workPackageID, paginationArgs(input.paginationInput, 30)...)
	return nil, output, err
}

func (s *Server) revisionGet(ctx context.Context, _ *sdk.CallToolRequest, input revisionGetInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	revisionID, err := input.RevisionID.value("revision_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.GetRevision(ctx, revisionID)
	return nil, output, err
}

func (s *Server) workPackageWatchersList(ctx context.Context, _ *sdk.CallToolRequest, input workPackageIDInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackageWatchers(ctx, workPackageID)
	return nil, output, err
}

func (s *Server) workPackageRelationsList(ctx context.Context, _ *sdk.CallToolRequest, input workPackageIDInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListWorkPackageRelations(ctx, workPackageID)
	return nil, output, err
}

func (s *Server) timeEntriesList(ctx context.Context, _ *sdk.CallToolRequest, input timeEntriesListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	output, err := client.ListTimeEntries(ctx, filtersValue(input.Filters), paginationArgs(input.paginationInput, 50)...)
	return nil, output, err
}

func (s *Server) timeEntryGet(ctx context.Context, _ *sdk.CallToolRequest, input timeEntryGetInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	entryID, err := input.TimeEntryID.value("time_entry_id")
	if err != nil {
		return nil, nil, err
	}
	output, err := client.GetTimeEntry(ctx, entryID)
	return nil, output, err
}

func (s *Server) membershipsList(ctx context.Context, _ *sdk.CallToolRequest, input membershipsListInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	var projectID any
	if input.ProjectID != nil {
		value, valueErr := input.ProjectID.value("project_id")
		if valueErr != nil {
			return nil, nil, valueErr
		}
		projectID = value
	}
	output, err := client.ListMemberships(ctx, projectID, paginationArgs(input.paginationInput, 100)...)
	return nil, output, err
}

func (s *Server) renderMarkdown(ctx context.Context, _ *sdk.CallToolRequest, input renderMarkdownInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return nil, nil, err
	}
	output, err := client.RenderMarkdown(ctx, input.Text)
	return nil, output, err
}
