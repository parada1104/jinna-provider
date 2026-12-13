package mcp

import (
	"context"
	"errors"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/parada1104/jinna-provider/internal/openproject"
	"strings"
)

// Write inputs intentionally mirror the shared OpenProject client operations.
// merge_json is an explicit, named overlay for custom fields and HAL relations;
// there is no generic URL, method, request body, shell, file, or token input.
type workPackageFormCreateInput struct {
	ProjectID identifier     `json:"project_id" jsonschema:"project identifier"`
	MergeJSON map[string]any `json:"merge_json,omitempty" jsonschema:"optional form payload overlay"`
}

type workPackageCreateInput struct {
	ProjectID   identifier     `json:"project_id" jsonschema:"project identifier"`
	TypeID      identifier     `json:"type_id" jsonschema:"work package type identifier"`
	Subject     string         `json:"subject" jsonschema:"work package subject"`
	Description *string        `json:"description,omitempty" jsonschema:"optional markdown description"`
	MergeJSON   map[string]any `json:"merge_json,omitempty" jsonschema:"optional payload overlay"`
	DryRun      bool           `json:"dry_run,omitempty" jsonschema:"validate the form without committing"`
}

type workPackageUpdateInput struct {
	WorkPackageID identifier     `json:"work_package_id" jsonschema:"work package identifier"`
	Subject       *string        `json:"subject,omitempty" jsonschema:"optional replacement subject"`
	Description   *string        `json:"description,omitempty" jsonschema:"optional markdown description"`
	StatusID      *identifier    `json:"status_id,omitempty" jsonschema:"optional status identifier"`
	StatusHref    string         `json:"status_href,omitempty" jsonschema:"optional status HAL href"`
	MergeJSON     map[string]any `json:"merge_json,omitempty" jsonschema:"optional payload overlay"`
	DryRun        bool           `json:"dry_run,omitempty" jsonschema:"validate the form without committing"`
}

type workPackageWatcherInput struct {
	WorkPackageID identifier `json:"work_package_id" jsonschema:"work package identifier"`
	UserID        identifier `json:"user_id" jsonschema:"user identifier"`
}

type workPackageRelationCreateInput struct {
	WorkPackageID   identifier `json:"work_package_id" jsonschema:"source work package identifier"`
	ToWorkPackageID identifier `json:"to_work_package_id" jsonschema:"target work package identifier"`
	RelationType    string     `json:"relation_type" jsonschema:"OpenProject relation type"`
	Description     *string    `json:"description,omitempty" jsonschema:"optional relation description"`
	Lag             *int       `json:"lag,omitempty" jsonschema:"optional relation lag in days"`
}

type workPackageRelationUpdateInput struct {
	RelationID   identifier `json:"relation_id" jsonschema:"relation identifier"`
	RelationType *string    `json:"relation_type,omitempty" jsonschema:"optional OpenProject relation type"`
	Description  *string    `json:"description,omitempty" jsonschema:"optional relation description"`
	Lag          *int       `json:"lag,omitempty" jsonschema:"optional relation lag in days"`
}

type workPackageRelationRemoveInput struct {
	RelationID identifier `json:"relation_id" jsonschema:"relation identifier"`
}

type workPackageCommentCreateInput struct {
	WorkPackageID identifier `json:"work_package_id" jsonschema:"work package identifier"`
	Comment       string     `json:"comment" jsonschema:"comment text"`
	Notify        *bool      `json:"notify,omitempty" jsonschema:"optional notification flag"`
}

type workPackageFormUpdateInput struct {
	WorkPackageID identifier     `json:"work_package_id" jsonschema:"work package identifier"`
	MergeJSON     map[string]any `json:"merge_json,omitempty" jsonschema:"optional form payload overlay"`
}

type timeEntryFormCreateInput struct {
	MergeJSON map[string]any `json:"merge_json,omitempty" jsonschema:"optional form payload overlay"`
}

type timeEntryFormUpdateInput struct {
	TimeEntryID identifier     `json:"time_entry_id" jsonschema:"time entry identifier"`
	MergeJSON   map[string]any `json:"merge_json,omitempty" jsonschema:"optional form payload overlay"`
}

type timeEntryCreateInput struct {
	Hours         *string        `json:"hours,omitempty" jsonschema:"optional ISO 8601 duration"`
	SpentOn       *string        `json:"spent_on,omitempty" jsonschema:"optional ISO 8601 date"`
	ProjectID     *identifier    `json:"project_id,omitempty" jsonschema:"optional project identifier"`
	WorkPackageID *identifier    `json:"work_package_id,omitempty" jsonschema:"optional work package identifier"`
	ActivityID    *identifier    `json:"activity_id,omitempty" jsonschema:"optional activity identifier"`
	Comment       *string        `json:"comment,omitempty" jsonschema:"optional comment text"`
	MergeJSON     map[string]any `json:"merge_json,omitempty" jsonschema:"optional payload overlay"`
	DryRun        bool           `json:"dry_run,omitempty" jsonschema:"validate the form without committing"`
}

type timeEntryUpdateInput struct {
	TimeEntryID   identifier     `json:"time_entry_id" jsonschema:"time entry identifier"`
	Hours         *string        `json:"hours,omitempty" jsonschema:"optional ISO 8601 duration"`
	SpentOn       *string        `json:"spent_on,omitempty" jsonschema:"optional ISO 8601 date"`
	ProjectID     *identifier    `json:"project_id,omitempty" jsonschema:"optional project identifier"`
	WorkPackageID *identifier    `json:"work_package_id,omitempty" jsonschema:"optional work package identifier"`
	ActivityID    *identifier    `json:"activity_id,omitempty" jsonschema:"optional activity identifier"`
	Comment       *string        `json:"comment,omitempty" jsonschema:"optional comment text"`
	MergeJSON     map[string]any `json:"merge_json,omitempty" jsonschema:"optional payload overlay"`
	DryRun        bool           `json:"dry_run,omitempty" jsonschema:"validate the form without committing"`
}

type timeEntryDeleteInput struct {
	TimeEntryID identifier `json:"time_entry_id" jsonschema:"time entry identifier"`
}

func writeTool(name, description string, inputSchema any, destructive bool) *sdk.Tool {
	return &sdk.Tool{
		Name:        name,
		Description: description,
		Annotations: &sdk.ToolAnnotations{DestructiveHint: &destructive},
		InputSchema: inputSchema,
	}
}

func registerWriteTools(server *Server) {
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_form_create",
		"Validate a work package create form and return its raw HAL response without committing.",
		inputSchema[workPackageFormCreateInput]("project_id"),
		false,
	), server.workPackageFormCreate)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_create",
		"Create a work package through the server-side form and dynamic commit link; dry_run returns the validated form.",
		inputSchema[workPackageCreateInput]("project_id", "type_id"),
		true,
	), server.workPackageCreate)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_update",
		"Update a work package using its current lockVersion and server-provided dynamic commit link; dry_run skips the commit.",
		inputSchema[workPackageUpdateInput]("work_package_id", "status_id"),
		true,
	), server.workPackageUpdate)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_watchers_add",
		"Add a user as a work package watcher.",
		inputSchema[workPackageWatcherInput]("work_package_id", "user_id"),
		false,
	), server.workPackageWatchersAdd)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_watchers_remove",
		"Remove a user from a work package watchers collection.",
		inputSchema[workPackageWatcherInput]("work_package_id", "user_id"),
		true,
	), server.workPackageWatchersRemove)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_relations_add",
		"Add a relation from a work package to another work package.",
		inputSchema[workPackageRelationCreateInput]("work_package_id", "to_work_package_id"),
		false,
	), server.workPackageRelationsAdd)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_relations_remove",
		"Remove a work package relation by identifier.",
		inputSchema[workPackageRelationRemoveInput]("relation_id"),
		true,
	), server.workPackageRelationsRemove)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_relations_update",
		"Update a work package relation's type, description, and/or lag.",
		inputSchema[workPackageRelationUpdateInput]("relation_id"),
		true,
	), server.workPackageRelationsUpdate)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_comment_create",
		"Post a comment activity on a work package.",
		inputSchema[workPackageCommentCreateInput]("work_package_id"),
		false,
	), server.workPackageCommentCreate)
	sdk.AddTool(server.sdkServer, writeTool(
		"work_package_form_update",
		"Validate a work package update form and return its raw HAL response without committing.",
		inputSchema[workPackageFormUpdateInput]("work_package_id"),
		false,
	), server.workPackageFormUpdate)
	sdk.AddTool(server.sdkServer, writeTool(
		"time_entry_form_create",
		"Validate a time entry create form and return its raw HAL response without committing.",
		inputSchema[timeEntryFormCreateInput](),
		false,
	), server.timeEntryFormCreate)
	sdk.AddTool(server.sdkServer, writeTool(
		"time_entry_form_update",
		"Validate a time entry update form and return its raw HAL response without committing.",
		inputSchema[timeEntryFormUpdateInput]("time_entry_id"),
		false,
	), server.timeEntryFormUpdate)
	sdk.AddTool(server.sdkServer, writeTool(
		"time_entry_create",
		"Create a time entry through the server-side form and dynamic commit link; dry_run returns the validated form.",
		inputSchema[timeEntryCreateInput]("project_id", "work_package_id", "activity_id"),
		true,
	), server.timeEntryCreate)
	sdk.AddTool(server.sdkServer, writeTool(
		"time_entry_update",
		"Update a time entry through the server-side form and dynamic commit link; dry_run skips the commit.",
		inputSchema[timeEntryUpdateInput]("time_entry_id", "project_id", "work_package_id", "activity_id"),
		true,
	), server.timeEntryUpdate)
	sdk.AddTool(server.sdkServer, writeTool(
		"time_entry_delete",
		"Delete a time entry by identifier.",
		inputSchema[timeEntryDeleteInput]("time_entry_id"),
		true,
	), server.timeEntryDelete)
}

func (s *Server) workPackageFormCreate(ctx context.Context, _ *sdk.CallToolRequest, input workPackageFormCreateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	projectID, err := input.ProjectID.value("project_id")
	if err != nil {
		return writeToolError(err)
	}
	var output map[string]any
	if input.MergeJSON == nil {
		output, err = client.GetCreateWorkPackageForm(ctx, projectID)
	} else {
		output, err = client.GetCreateWorkPackageForm(ctx, projectID, input.MergeJSON)
	}
	return writeToolResponse(output, err)
}

func (s *Server) workPackageCreate(ctx context.Context, _ *sdk.CallToolRequest, input workPackageCreateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	projectID, err := input.ProjectID.value("project_id")
	if err != nil {
		return writeToolError(err)
	}
	typeID, err := input.TypeID.value("type_id")
	if err != nil {
		return writeToolError(err)
	}
	output, err := client.CreateWorkPackage(ctx, projectID, typeID, input.Subject, input.Description, input.MergeJSON, input.DryRun)
	return writeToolResponse(output, err)
}

func (s *Server) workPackageUpdate(ctx context.Context, _ *sdk.CallToolRequest, input workPackageUpdateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	var statusID any
	if input.StatusID != nil {
		value, valueErr := input.StatusID.value("status_id")
		if valueErr != nil {
			return writeToolError(valueErr)
		}
		statusID = value
	}
	if input.Subject == nil && input.Description == nil && input.StatusID == nil && strings.TrimSpace(input.StatusHref) == "" && input.MergeJSON == nil {
		return writeToolError(errors.New("work package update requires at least one update field"))
	}
	output, err := client.UpdateWorkPackage(ctx, workPackageID, input.Subject, input.Description, statusID, input.StatusHref, input.MergeJSON, input.DryRun)
	return writeToolResponse(output, err)
}

func (s *Server) workPackageWatchersAdd(ctx context.Context, _ *sdk.CallToolRequest, input workPackageWatcherInput) (*sdk.CallToolResult, map[string]any, error) {
	return s.workPackageWatcherMutation(ctx, input, false)
}

func (s *Server) workPackageWatchersRemove(ctx context.Context, _ *sdk.CallToolRequest, input workPackageWatcherInput) (*sdk.CallToolResult, map[string]any, error) {
	return s.workPackageWatcherMutation(ctx, input, true)
}

func (s *Server) workPackageWatcherMutation(ctx context.Context, input workPackageWatcherInput, remove bool) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	userID, err := input.UserID.value("user_id")
	if err != nil {
		return writeToolError(err)
	}
	var output map[string]any
	if remove {
		output, err = client.RemoveWorkPackageWatcher(ctx, workPackageID, userID)
	} else {
		output, err = client.AddWorkPackageWatcher(ctx, workPackageID, userID)
	}
	return writeToolResponse(output, err)
}

func (s *Server) workPackageRelationsAdd(ctx context.Context, _ *sdk.CallToolRequest, input workPackageRelationCreateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	toWorkPackageID, err := input.ToWorkPackageID.value("to_work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	if strings.TrimSpace(input.RelationType) == "" {
		return writeToolError(errors.New("relation_type must not be empty"))
	}
	var output map[string]any
	if input.Description == nil && input.Lag == nil {
		output, err = client.AddWorkPackageRelation(ctx, workPackageID, toWorkPackageID, input.RelationType)
	} else {
		output, err = client.AddWorkPackageRelation(ctx, workPackageID, toWorkPackageID, input.RelationType, openproject.RelationOptions{
			Description: input.Description,
			Lag:         input.Lag,
		})
	}
	return writeToolResponse(output, err)
}

func (s *Server) workPackageRelationsRemove(ctx context.Context, _ *sdk.CallToolRequest, input workPackageRelationRemoveInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	relationID, err := input.RelationID.value("relation_id")
	if err != nil {
		return writeToolError(err)
	}
	output, err := client.RemoveRelation(ctx, relationID)
	return writeToolResponse(output, err)
}

func (s *Server) workPackageRelationsUpdate(ctx context.Context, _ *sdk.CallToolRequest, input workPackageRelationUpdateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	relationID, err := input.RelationID.value("relation_id")
	if err != nil {
		return writeToolError(err)
	}
	if input.RelationType == nil && input.Description == nil && input.Lag == nil {
		return writeToolError(errors.New("relation update requires at least one update field"))
	}
	if input.RelationType != nil && strings.TrimSpace(*input.RelationType) == "" {
		return writeToolError(errors.New("relation_type must not be empty"))
	}
	output, err := client.UpdateRelation(ctx, relationID, input.RelationType, input.Description, input.Lag)
	return writeToolResponse(output, err)
}

func (s *Server) workPackageCommentCreate(ctx context.Context, _ *sdk.CallToolRequest, input workPackageCommentCreateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	if strings.TrimSpace(input.Comment) == "" {
		return writeToolError(errors.New("comment must not be empty"))
	}
	output, err := client.CommentWorkPackage(ctx, workPackageID, input.Comment, input.Notify)
	return writeToolResponse(output, err)
}

func (s *Server) workPackageFormUpdate(ctx context.Context, _ *sdk.CallToolRequest, input workPackageFormUpdateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	workPackageID, err := input.WorkPackageID.value("work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	var output map[string]any
	if input.MergeJSON == nil {
		output, err = client.GetUpdateWorkPackageForm(ctx, workPackageID)
	} else {
		output, err = client.GetUpdateWorkPackageForm(ctx, workPackageID, input.MergeJSON)
	}
	return writeToolResponse(output, err)
}

func (s *Server) timeEntryFormCreate(ctx context.Context, _ *sdk.CallToolRequest, input timeEntryFormCreateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	var output map[string]any
	if input.MergeJSON == nil {
		output, err = client.GetCreateTimeEntryForm(ctx)
	} else {
		output, err = client.GetCreateTimeEntryForm(ctx, input.MergeJSON)
	}
	return writeToolResponse(output, err)
}

func (s *Server) timeEntryFormUpdate(ctx context.Context, _ *sdk.CallToolRequest, input timeEntryFormUpdateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	timeEntryID, err := input.TimeEntryID.value("time_entry_id")
	if err != nil {
		return writeToolError(err)
	}
	var output map[string]any
	if input.MergeJSON == nil {
		output, err = client.GetUpdateTimeEntryForm(ctx, timeEntryID)
	} else {
		output, err = client.GetUpdateTimeEntryForm(ctx, timeEntryID, input.MergeJSON)
	}
	return writeToolResponse(output, err)
}

func optionalIdentifierValue(id *identifier, name string) (any, error) {
	if id == nil {
		return nil, nil
	}
	return id.value(name)
}

func (s *Server) timeEntryCreate(ctx context.Context, _ *sdk.CallToolRequest, input timeEntryCreateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	if input.Hours != nil && strings.TrimSpace(*input.Hours) == "" {
		return writeToolError(errors.New("hours must not be empty"))
	}
	if input.SpentOn != nil && strings.TrimSpace(*input.SpentOn) == "" {
		return writeToolError(errors.New("spent_on must not be empty"))
	}
	var hours, spentOn string
	if input.Hours != nil {
		hours = *input.Hours
	}
	if input.SpentOn != nil {
		spentOn = *input.SpentOn
	}
	if hours == "" && input.MergeJSON == nil {
		return writeToolError(errors.New("time entry create requires hours or merge_json"))
	}
	projectID, err := optionalIdentifierValue(input.ProjectID, "project_id")
	if err != nil {
		return writeToolError(err)
	}
	workPackageID, err := optionalIdentifierValue(input.WorkPackageID, "work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	activityID, err := optionalIdentifierValue(input.ActivityID, "activity_id")
	if err != nil {
		return writeToolError(err)
	}
	output, err := client.CreateTimeEntry(ctx, hours, spentOn, projectID, workPackageID, activityID, input.Comment, input.MergeJSON, input.DryRun)
	return writeToolResponse(output, err)
}

func (s *Server) timeEntryUpdate(ctx context.Context, _ *sdk.CallToolRequest, input timeEntryUpdateInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	timeEntryID, err := input.TimeEntryID.value("time_entry_id")
	if err != nil {
		return writeToolError(err)
	}
	if input.Hours == nil && input.SpentOn == nil && input.ProjectID == nil && input.WorkPackageID == nil && input.ActivityID == nil && input.Comment == nil && input.MergeJSON == nil {
		return writeToolError(errors.New("time entry update requires at least one update field"))
	}
	if input.Hours != nil && strings.TrimSpace(*input.Hours) == "" {
		return writeToolError(errors.New("hours must not be empty"))
	}
	if input.SpentOn != nil && strings.TrimSpace(*input.SpentOn) == "" {
		return writeToolError(errors.New("spent_on must not be empty"))
	}
	projectID, err := optionalIdentifierValue(input.ProjectID, "project_id")
	if err != nil {
		return writeToolError(err)
	}
	workPackageID, err := optionalIdentifierValue(input.WorkPackageID, "work_package_id")
	if err != nil {
		return writeToolError(err)
	}
	activityID, err := optionalIdentifierValue(input.ActivityID, "activity_id")
	if err != nil {
		return writeToolError(err)
	}
	output, err := client.UpdateTimeEntry(ctx, timeEntryID, input.Hours, input.SpentOn, projectID, workPackageID, activityID, input.Comment, input.MergeJSON, input.DryRun)
	return writeToolResponse(output, err)
}

func (s *Server) timeEntryDelete(ctx context.Context, _ *sdk.CallToolRequest, input timeEntryDeleteInput) (*sdk.CallToolResult, map[string]any, error) {
	client, err := s.toolClient()
	if err != nil {
		return writeToolError(err)
	}
	timeEntryID, err := input.TimeEntryID.value("time_entry_id")
	if err != nil {
		return writeToolError(err)
	}
	output, err := client.DeleteTimeEntry(ctx, timeEntryID)
	return writeToolResponse(output, err)
}

// writeToolResponse turns typed client failures into structured MCP tool errors
// while retaining the shared client's redacted, bounded form/HAL data.
func writeToolResponse(output map[string]any, err error) (*sdk.CallToolResult, map[string]any, error) {
	if err == nil {
		return nil, output, nil
	}
	return writeToolError(err)
}

func writeToolError(err error) (*sdk.CallToolResult, map[string]any, error) {
	if err == nil {
		return nil, nil, nil
	}
	kind := "error"
	details := map[string]any{"message": err.Error()}

	var validationErr *openproject.ValidationError
	if errors.As(err, &validationErr) {
		kind = validationErr.Kind()
		details["message"] = validationErr.Error()
		details["body"] = validationErr.Body
		details["validationErrors"] = validationErr.ValidationErrors
	}
	var apiErr *openproject.APIError
	if errors.As(err, &apiErr) {
		kind = apiErr.Kind()
		details["message"] = apiErr.Error()
		details["statusCode"] = apiErr.StatusCode
		details["errorIdentifier"] = apiErr.ErrorIdentifier
		details["body"] = apiErr.Body
		if apiErr.RawBody != "" {
			details["rawBody"] = apiErr.RawBody
		}
	}
	var transportErr *openproject.TransportError
	if errors.As(err, &transportErr) {
		kind = transportErr.Kind()
		details["message"] = transportErr.Error()
		details["operation"] = transportErr.Operation
		details["url"] = transportErr.URL
	}
	details = openproject.BoundDiagnosticMap(details)
	return &sdk.CallToolResult{IsError: true}, map[string]any{
		"error": map[string]any{
			"kind":    kind,
			"details": details,
		},
	}, nil
}
