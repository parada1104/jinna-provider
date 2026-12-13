package openproject

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
)

// GetMe returns the authenticated user object without narrowing its fields.
func (c *Client) GetMe(ctx context.Context) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("users/me"), nil, nil)
}

// ListProjects returns one page of projects. Omitted pagination arguments use
// the reference defaults of pageSize=100 and offset=1. A single argument
// overrides pageSize; two arguments override pageSize and offset.
func (c *Client) ListProjects(ctx context.Context, pagination ...int) (map[string]any, error) {
	return c.ListProjectsWithFilters(ctx, nil, pagination...)
}

// ListProjectsWithFilters returns one page of projects with optional JSON-encoded
// filters and reference defaults of pageSize=100 and offset=1.
func (c *Client) ListProjectsWithFilters(ctx context.Context, filters any, pagination ...int) (map[string]any, error) {
	return c.listCollection(ctx, "projects", 100, filters, pagination)
}

// ListStatuses returns the raw status collection.
func (c *Client) ListStatuses(ctx context.Context) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("statuses"), nil, nil)
}

// ListTypes returns the raw global type collection.
func (c *Client) ListTypes(ctx context.Context) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("types"), nil, nil)
}

// ListUsers returns one page of users with optional JSON-encoded filters and
// reference defaults of pageSize=100 and offset=1.
func (c *Client) ListUsers(ctx context.Context, filters any, pagination ...int) (map[string]any, error) {
	return c.listCollection(ctx, "users", 100, filters, pagination)
}

// ListTypesForProject returns the raw type collection for a project identifier
// or numeric project ID.
func (c *Client) ListTypesForProject(ctx context.Context, projectID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("projects/"+identifier(projectID)+"/types"), nil, nil)
}

// ListAvailableAssigneesForWorkspace returns assignees available in a workspace.
func (c *Client) ListAvailableAssigneesForWorkspace(ctx context.Context, workspaceID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("workspaces/"+identifier(workspaceID)+"/available_assignees"), nil, nil)
}

// ListAvailableAssigneesForProject returns assignees available in a project.
func (c *Client) ListAvailableAssigneesForProject(ctx context.Context, projectID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("projects/"+identifier(projectID)+"/available_assignees"), nil, nil)
}

// ListAvailableAssignees first tries the workspace endpoint and falls back to
// the project endpoint only when the workspace endpoint returns HTTP 404.
func (c *Client) ListAvailableAssignees(ctx context.Context, projectOrWorkspaceID any) (map[string]any, error) {
	result, err := c.ListAvailableAssigneesForWorkspace(ctx, projectOrWorkspaceID)
	if err == nil {
		return result, nil
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
		return nil, err
	}
	return c.ListAvailableAssigneesForProject(ctx, projectOrWorkspaceID)
}

// ListWorkPackages returns one page of global or project work packages.
// When projectID is nil or blank, the global work_packages endpoint is queried.
// Omitted pagination uses pageSize=50 and offset=1; one argument overrides
// pageSize and two override both values. Filters, when non-nil, are
// JSON-encoded as one query value, matching the APIv3 collection contract.
func (c *Client) ListWorkPackages(ctx context.Context, projectID any, filters any, pagination ...int) (map[string]any, error) {
	pageSize, offset := paginationDefaults(pagination, 50, 1)
	params, err := collectionParams(pageSize, offset, filters)
	if err != nil {
		return nil, err
	}
	path := "work_packages"
	if isNonEmptyID(projectID) {
		path = "projects/" + identifier(projectID) + "/work_packages"
	}
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, params)
}

// CommentWorkPackage posts a comment activity to a work package. When notify is
// non-nil, the notify query parameter is set to true or false.
func (c *Client) CommentWorkPackage(ctx context.Context, workPackageID any, comment string, notify *bool) (map[string]any, error) {
	body := map[string]any{
		"comment": map[string]any{"raw": comment},
	}
	var params url.Values
	if notify != nil {
		params = url.Values{"notify": {strconv.FormatBool(*notify)}}
	}
	path := "work_packages/" + identifier(workPackageID) + "/activities"
	return c.RequestJSON(ctx, http.MethodPost, c.endpoint(path), body, params)
}

// GetWorkPackage returns one work package without narrowing its HAL fields.
func (c *Client) GetWorkPackage(ctx context.Context, workPackageID any) (map[string]any, error) {
	path := "work_packages/" + identifier(workPackageID)
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, nil)
}

// ListWorkPackageActivities returns one page of a work package's activities.
// Omitted pagination uses the reference defaults of pageSize=30 and offset=1.
func (c *Client) ListWorkPackageActivities(ctx context.Context, workPackageID any, pagination ...int) (map[string]any, error) {
	return c.listWorkPackageCollection(ctx, workPackageID, "activities", 30, pagination)
}

// ListWorkPackageAvailableProjects returns projects available for a work
// package. Omitted pagination uses the reference defaults of pageSize=50 and
// offset=1.
func (c *Client) ListWorkPackageAvailableProjects(ctx context.Context, workPackageID any, pagination ...int) (map[string]any, error) {
	return c.listWorkPackageCollection(ctx, workPackageID, "available_projects", 50, pagination)
}

// ListWorkPackageAvailableRelationCandidates returns work packages available
// as relation targets. Omitted pagination uses pageSize=50 and offset=1.
func (c *Client) ListWorkPackageAvailableRelationCandidates(ctx context.Context, workPackageID any, pagination ...int) (map[string]any, error) {
	return c.listWorkPackageCollection(ctx, workPackageID, "available_relation_candidates", 50, pagination)
}

// ListWorkPackageAvailableWatchers returns users available as watchers.
// Omitted pagination uses the reference defaults of pageSize=50 and offset=1.
func (c *Client) ListWorkPackageAvailableWatchers(ctx context.Context, workPackageID any, pagination ...int) (map[string]any, error) {
	return c.listWorkPackageCollection(ctx, workPackageID, "available_watchers", 50, pagination)
}

// ListWorkPackageRevisions returns one page of a work package's revisions.
// Omitted pagination uses the reference defaults of pageSize=30 and offset=1.
func (c *Client) ListWorkPackageRevisions(ctx context.Context, workPackageID any, pagination ...int) (map[string]any, error) {
	return c.listWorkPackageCollection(ctx, workPackageID, "revisions", 30, pagination)
}

// GetRevision returns a revision object and propagates API errors unchanged.
func (c *Client) GetRevision(ctx context.Context, revisionID any) (map[string]any, error) {
	path := "revisions/" + identifier(revisionID)
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, nil)
}

func (c *Client) listWorkPackageCollection(ctx context.Context, workPackageID any, resource string, defaultPageSize int, pagination []int) (map[string]any, error) {
	pageSize, offset := paginationDefaults(pagination, defaultPageSize, 1)
	params, err := collectionParams(pageSize, offset, nil)
	if err != nil {
		return nil, err
	}
	path := "work_packages/" + identifier(workPackageID) + "/" + resource
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, params)
}

// ListQueries returns one page of global or project-scoped queries. A nil
// projectID selects the global endpoint. Omitted pagination uses pageSize=50
// and offset=1; one argument overrides pageSize and two override both values.
func (c *Client) ListQueries(ctx context.Context, projectID any, pagination ...int) (map[string]any, error) {
	path := "queries"
	if projectID != nil {
		path = "projects/" + identifier(projectID) + "/queries"
	}
	pageSize, offset := paginationDefaults(pagination, 50, 1)
	params, err := collectionParams(pageSize, offset, nil)
	if err != nil {
		return nil, err
	}
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, params)
}

// GetQuery returns a query object by ID.
func (c *Client) GetQuery(ctx context.Context, queryID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("queries/"+identifier(queryID)), nil, nil)
}

// GetDefaultQuery returns the global default query or a project-scoped default
// when projectID is non-nil.
func (c *Client) GetDefaultQuery(ctx context.Context, projectID any) (map[string]any, error) {
	path := "queries/default"
	if projectID != nil {
		path = "projects/" + identifier(projectID) + "/queries/default"
	}
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, nil)
}

// ListPriorities returns the raw priority collection.
func (c *Client) ListPriorities(ctx context.Context) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("priorities"), nil, nil)
}

// ListCategoriesForProject returns the raw category collection for a project.
func (c *Client) ListCategoriesForProject(ctx context.Context, projectID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("projects/"+identifier(projectID)+"/categories"), nil, nil)
}

// ListVersionsForProject returns the raw version collection for a project.
func (c *Client) ListVersionsForProject(ctx context.Context, projectID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("projects/"+identifier(projectID)+"/versions"), nil, nil)
}

// ListVersions returns the global version collection with optional JSON-encoded filters.
func (c *Client) ListVersions(ctx context.Context, filters any) (map[string]any, error) {
	var params url.Values
	if hasFilters(filters) {
		encoded, err := json.Marshal(filters)
		if err != nil {
			return nil, err
		}
		params = url.Values{"filters": {string(encoded)}}
	}
	return c.RequestJSON(ctx, "GET", c.endpoint("versions"), nil, params)
}

// ListWorkPackageWatchers returns the raw watcher collection for a work package.
func (c *Client) ListWorkPackageWatchers(ctx context.Context, workPackageID any) (map[string]any, error) {
	path := "work_packages/" + identifier(workPackageID) + "/watchers"
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, nil)
}

// AddWorkPackageWatcher adds a user as a work package watcher. OpenProject
// accepts this action without a request body and may return an empty response.
func (c *Client) AddWorkPackageWatcher(ctx context.Context, workPackageID, userID any) (map[string]any, error) {
	path := "work_packages/" + identifier(workPackageID) + "/watchers/" + identifier(userID)
	return c.RequestJSON(ctx, "POST", c.endpoint(path), nil, nil)
}

// RemoveWorkPackageWatcher removes a user from a work package's watchers.
func (c *Client) RemoveWorkPackageWatcher(ctx context.Context, workPackageID, userID any) (map[string]any, error) {
	path := "work_packages/" + identifier(workPackageID) + "/watchers/" + identifier(userID)
	return c.RequestJSON(ctx, "DELETE", c.endpoint(path), nil, nil)
}

// ListWorkPackageRelations returns the raw collection of relations involving a
// work package. OpenProject v18 answers the old work_packages/{id}/relations
// listing with a 308 to this same /relations query, so it is called directly.
func (c *Client) ListWorkPackageRelations(ctx context.Context, workPackageID any) (map[string]any, error) {
	filters, err := json.Marshal([]map[string]any{{"involved": map[string]any{"operator": "=", "values": []string{identifier(workPackageID)}}}})
	if err != nil {
		return nil, err
	}
	return c.RequestJSON(ctx, "GET", c.endpoint("relations"), nil, url.Values{"filters": {string(filters)}})
}

// RelationOptions supplies optional fields when creating a work package relation.
type RelationOptions struct {
	Description *string
	Lag         *int
}

// AddWorkPackageRelation creates a relation whose target is represented by the
// APIv3 work-package HAL link required by OpenProject.
func (c *Client) AddWorkPackageRelation(ctx context.Context, workPackageID, toWorkPackageID any, relationType string, options ...RelationOptions) (map[string]any, error) {
	body := map[string]any{
		"type": relationType,
		"_links": map[string]any{
			"to": map[string]any{"href": "/api/v3/work_packages/" + identifier(toWorkPackageID)},
		},
	}
	if len(options) > 0 {
		if options[0].Description != nil {
			body["description"] = *options[0].Description
		}
		if options[0].Lag != nil {
			body["lag"] = *options[0].Lag
		}
	}
	path := "work_packages/" + identifier(workPackageID) + "/relations"
	return c.RequestJSON(ctx, "POST", c.endpoint(path), body, nil)
}

// GetRelation returns a relation by its APIv3 identifier.
func (c *Client) GetRelation(ctx context.Context, relationID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("relations/"+identifier(relationID)), nil, nil)
}

// UpdateRelation updates a relation's type, description, and/or lag.
func (c *Client) UpdateRelation(ctx context.Context, relationID any, relationType *string, description *string, lag *int) (map[string]any, error) {
	body := map[string]any{}
	if relationType != nil {
		body["type"] = *relationType
	}
	if description != nil {
		body["description"] = *description
	}
	if lag != nil {
		body["lag"] = *lag
	}
	return c.RequestJSON(ctx, http.MethodPatch, c.endpoint("relations/"+identifier(relationID)), body, nil)
}

// RemoveRelation deletes a relation by its APIv3 identifier.
func (c *Client) RemoveRelation(ctx context.Context, relationID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "DELETE", c.endpoint("relations/"+identifier(relationID)), nil, nil)
}

// ListTimeEntries returns one page of time entries. Omitted pagination uses the
// reference defaults of pageSize=50 and offset=1; filters are encoded as one
// JSON query value when non-nil.
func (c *Client) ListTimeEntries(ctx context.Context, filters any, pagination ...int) (map[string]any, error) {
	pageSize, offset := paginationDefaults(pagination, 50, 1)
	params, err := collectionParams(pageSize, offset, filters)
	if err != nil {
		return nil, err
	}
	return c.RequestJSON(ctx, "GET", c.endpoint("time_entries"), nil, params)
}

// GetTimeEntry returns one raw time-entry object by identifier.
func (c *Client) GetTimeEntry(ctx context.Context, entryID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("time_entries/"+identifier(entryID)), nil, nil)
}

// GetCreateTimeEntryForm posts a payload to the time-entry create form,
// defaulting a nil or omitted body to {}.
func (c *Client) GetCreateTimeEntryForm(ctx context.Context, body ...map[string]any) (map[string]any, error) {
	var requestBody map[string]any
	if len(body) > 0 {
		requestBody = body[0]
	}
	if requestBody == nil {
		requestBody = map[string]any{}
	}
	return c.RequestJSON(ctx, http.MethodPost, c.endpoint("time_entries/form"), requestBody, nil)
}

// GetUpdateTimeEntryForm posts a payload to the time-entry update form,
// defaulting a nil or omitted body to {}.
func (c *Client) GetUpdateTimeEntryForm(ctx context.Context, entryID any, body ...map[string]any) (map[string]any, error) {
	var requestBody map[string]any
	if len(body) > 0 {
		requestBody = body[0]
	}
	if requestBody == nil {
		requestBody = map[string]any{}
	}
	path := "time_entries/" + identifier(entryID) + "/form"
	return c.RequestJSON(ctx, http.MethodPost, c.endpoint(path), requestBody, nil)
}

// GetTimeEntryActivity returns one time-entry activity by identifier.
func (c *Client) GetTimeEntryActivity(ctx context.Context, activityID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("time_entries/activities/"+identifier(activityID)), nil, nil)
}

// GetTimeEntrySchema returns the time-entry schema.
func (c *Client) GetTimeEntrySchema(ctx context.Context) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("time_entries/schema"), nil, nil)
}

// CreateTimeEntry validates a time-entry payload through OpenProject's form
// endpoint before optionally committing it through the server-provided HAL
// commit link. It never guesses a commit resource path or retries writes.
func (c *Client) CreateTimeEntry(
	ctx context.Context,
	hours, spentOn string,
	projectID, workPackageID, activityID any,
	comment *string,
	extraPayload map[string]any,
	dryRun bool,
) (map[string]any, error) {
	bootstrap, err := c.GetCreateTimeEntryForm(ctx)
	if err != nil {
		return nil, err
	}
	payload, ok := embeddedObject(bootstrap, "payload")
	if !ok || len(payload) == 0 {
		return nil, newFormAPIError("Create time entry form returned no payload", bootstrap, c.token)
	}

	updates := map[string]any{}
	if hours != "" {
		updates["hours"] = hours
	}
	if spentOn != "" {
		updates["spentOn"] = spentOn
	}
	if comment != nil {
		updates["comment"] = map[string]any{"raw": *comment}
	}
	if links := buildTimeEntryLinks(projectID, workPackageID, activityID); len(links) > 0 {
		updates["_links"] = links
	}
	if extraPayload != nil {
		updates = DeepMergeJSON(updates, extraPayload)
	}
	merged := DeepMergeJSON(payload, updates)

	validated, err := c.GetCreateTimeEntryForm(ctx, merged)
	if err != nil {
		return nil, err
	}
	if validationErrors := ExtractValidationErrors(validated); validationErrors != nil {
		return nil, newFormValidationError(validated, validationErrors, "create", c.token)
	}
	if dryRun {
		return validated, nil
	}

	finalPayload, ok := embeddedObject(validated, "payload")
	if !ok || len(finalPayload) == 0 {
		return nil, newFormAPIError("Create time entry form missing embedded payload", validated, c.token)
	}
	commitHref, err := c.ResolveCommitHref(validated)
	if err != nil {
		return nil, newFormAPIError("No commit link on create time entry form (check permissions or validation).", validated, c.token)
	}
	return c.RequestJSON(ctx, http.MethodPost, commitHref, finalPayload, nil)
}

// UpdateTimeEntry validates an update through the server-provided form and
// optionally commits the embedded payload using the server-provided dynamic
// PATCH link. TimeEntry has no lockVersion in OpenProject APIv3.
func (c *Client) UpdateTimeEntry(
	ctx context.Context,
	entryID any,
	hours, spentOn *string,
	projectID, workPackageID, activityID any,
	comment *string,
	extraPayload map[string]any,
	dryRun bool,
) (map[string]any, error) {
	body := map[string]any{}
	if hours != nil {
		body["hours"] = *hours
	}
	if spentOn != nil {
		body["spentOn"] = *spentOn
	}
	if comment != nil {
		body["comment"] = map[string]any{"raw": *comment}
	}
	if links := buildTimeEntryLinks(projectID, workPackageID, activityID); len(links) > 0 {
		body["_links"] = links
	}
	if extraPayload != nil {
		body = DeepMergeJSON(body, extraPayload)
	}

	form, err := c.GetUpdateTimeEntryForm(ctx, entryID, body)
	if err != nil {
		return nil, err
	}
	if validationErrors := ExtractValidationErrors(form); validationErrors != nil {
		return nil, newFormValidationError(form, validationErrors, "update", c.token)
	}
	if dryRun {
		return form, nil
	}

	commitHref, err := c.ResolveCommitHref(form)
	if err != nil {
		return nil, newFormAPIError("No commit link on update time entry form (check permissions or validation).", form, c.token)
	}
	payload, ok := embeddedObject(form, "payload")
	if !ok || len(payload) == 0 {
		return nil, newFormAPIError("Update time entry form missing embedded payload", form, c.token)
	}
	return c.RequestJSON(ctx, http.MethodPatch, commitHref, payload, nil)
}

// DeleteTimeEntry deletes a time entry by its APIv3 identifier.
func (c *Client) DeleteTimeEntry(ctx context.Context, entryID any) (map[string]any, error) {
	return c.RequestJSON(ctx, http.MethodDelete, c.endpoint("time_entries/"+identifier(entryID)), nil, nil)
}

func buildTimeEntryLinks(projectID, workPackageID, activityID any) map[string]any {
	links := map[string]any{}
	if isNonEmptyID(projectID) {
		links["project"] = map[string]any{"href": "/api/v3/projects/" + identifier(projectID)}
	}
	if isNonEmptyID(workPackageID) {
		links["entity"] = map[string]any{"href": "/api/v3/work_packages/" + identifier(workPackageID)}
	}
	if isNonEmptyID(activityID) {
		links["activity"] = map[string]any{"href": "/api/v3/time_entries/activities/" + identifier(activityID)}
	}
	return links
}

// ListMemberships returns one page of memberships. A non-nil project ID is
// represented using OpenProject's project equality filter shape.
func (c *Client) ListMemberships(ctx context.Context, projectID any, pagination ...int) (map[string]any, error) {
	pageSize, offset := paginationDefaults(pagination, 100, 1)
	var filters any
	if projectID != nil {
		filters = []map[string]any{{
			"project": map[string]any{
				"operator": "=",
				"values":   []string{identifier(projectID)},
			},
		}}
	}
	params, err := collectionParams(pageSize, offset, filters)
	if err != nil {
		return nil, err
	}
	return c.RequestJSON(ctx, "GET", c.endpoint("memberships"), nil, params)
}

func (c *Client) postCreateWorkPackageForm(ctx context.Context, projectID any, body map[string]any) (map[string]any, error) {
	if body == nil {
		body = map[string]any{}
	}
	path := "projects/" + identifier(projectID) + "/work_packages/form"
	return c.RequestJSON(ctx, "POST", c.endpoint(path), body, nil)
}

// GetCreateWorkPackageForm posts a caller-supplied payload to the create form.
// With no body, it sends the empty JSON object used to bootstrap a form.
func (c *Client) GetCreateWorkPackageForm(ctx context.Context, projectID any, body ...map[string]any) (map[string]any, error) {
	var requestBody map[string]any
	if len(body) > 0 {
		requestBody = body[0]
	}
	return c.postCreateWorkPackageForm(ctx, projectID, requestBody)
}

// CreateWorkPackage validates a work-package payload through OpenProject's
// form endpoint before optionally committing it through the server-provided
// HAL commit link. It never guesses a commit resource path or retries writes.
func (c *Client) CreateWorkPackage(
	ctx context.Context,
	projectID, typeID any,
	subject string,
	description *string,
	extraPayload map[string]any,
	dryRun bool,
) (map[string]any, error) {
	bootstrap, err := c.GetCreateWorkPackageForm(ctx, projectID)
	if err != nil {
		return nil, err
	}
	payload, ok := embeddedObject(bootstrap, "payload")
	if !ok || len(payload) == 0 {
		return nil, newFormAPIError("Create form returned no payload", bootstrap, c.token)
	}

	updates := map[string]any{
		"subject": subject,
		"_links": map[string]any{
			"type":    map[string]any{"href": "/api/v3/types/" + identifier(typeID)},
			"project": map[string]any{"href": "/api/v3/projects/" + identifier(projectID)},
		},
	}
	if description != nil {
		updates["description"] = map[string]any{"format": "markdown", "raw": *description}
	}
	if extraPayload != nil {
		updates = DeepMergeJSON(updates, extraPayload)
	}
	merged := DeepMergeJSON(payload, updates)

	validated, err := c.GetCreateWorkPackageForm(ctx, projectID, merged)
	if err != nil {
		return nil, err
	}
	if validationErrors := ExtractValidationErrors(validated); validationErrors != nil {
		return nil, newFormValidationError(validated, validationErrors, "create", c.token)
	}
	if dryRun {
		return validated, nil
	}

	finalPayload, ok := embeddedObject(validated, "payload")
	if !ok || len(finalPayload) == 0 {
		return nil, newFormAPIError("Create form missing embedded payload", validated, c.token)
	}
	commitHref, err := c.ResolveCommitHref(validated)
	if err != nil {
		return nil, newFormAPIError("No commit link on create form (check permissions or validation).", validated, c.token)
	}
	return c.RequestJSON(ctx, http.MethodPost, commitHref, finalPayload, nil)
}

// postUpdateWorkPackageForm validates an update payload against the server-side
// work-package form. The form response owns both validation errors and the
// eventual commit href; callers must not infer a resource path.
func (c *Client) postUpdateWorkPackageForm(ctx context.Context, workPackageID any, body map[string]any) (map[string]any, error) {
	if body == nil {
		body = map[string]any{}
	}
	path := "work_packages/" + identifier(workPackageID) + "/form"
	return c.RequestJSON(ctx, http.MethodPost, c.endpoint(path), body, nil)
}

// GetUpdateWorkPackageForm posts a caller-supplied payload to the work-package
// update form. When no body is provided, the body is nil, or the body omits a
// non-nil lockVersion, it first fetches the work package to obtain its current
// lockVersion (required by OpenProject v18 to avoid HTTP 409 UpdateConflict)
// and merges it without mutating the caller's map. When the caller supplies a
// non-nil lockVersion (including 0), it is sent directly without a prior GET.
func (c *Client) GetUpdateWorkPackageForm(ctx context.Context, workPackageID any, body ...map[string]any) (map[string]any, error) {
	var requestBody map[string]any
	if len(body) > 0 {
		requestBody = body[0]
	}
	if requestBody != nil {
		if lv, ok := requestBody["lockVersion"]; ok && lv != nil {
			return c.postUpdateWorkPackageForm(ctx, workPackageID, requestBody)
		}
	}

	current, err := c.GetWorkPackage(ctx, workPackageID)
	if err != nil {
		return nil, err
	}
	lockVersion, ok := current["lockVersion"]
	if !ok || lockVersion == nil {
		return nil, newFormAPIError("Work package has no lockVersion", current, c.token)
	}

	base := map[string]any{"lockVersion": lockVersion}
	if requestBody != nil {
		base = DeepMergeJSON(base, requestBody)
		base["lockVersion"] = lockVersion
	}
	return c.postUpdateWorkPackageForm(ctx, workPackageID, base)
}

// UpdateWorkPackage gets the current lockVersion, validates an update through
// the server-provided form, and optionally commits the embedded payload using
// the server-provided dynamic PATCH link. It never retries writes or guesses a
// commit resource path.
func (c *Client) UpdateWorkPackage(
	ctx context.Context,
	workPackageID any,
	subject *string,
	description *string,
	statusID any,
	statusHref string,
	extraPayload map[string]any,
	dryRun bool,
) (map[string]any, error) {
	current, err := c.GetWorkPackage(ctx, workPackageID)
	if err != nil {
		return nil, err
	}
	lockVersion, ok := current["lockVersion"]
	if !ok || lockVersion == nil {
		return nil, newFormAPIError("Work package has no lockVersion", current, c.token)
	}

	body := map[string]any{"lockVersion": lockVersion}
	if subject != nil {
		body["subject"] = *subject
	}
	if description != nil {
		body["description"] = map[string]any{"format": "markdown", "raw": *description}
	}
	if statusHref != "" {
		body["_links"] = map[string]any{"status": map[string]any{"href": statusHref}}
	} else if statusID != nil {
		body["_links"] = map[string]any{"status": map[string]any{"href": "/api/v3/statuses/" + identifier(statusID)}}
	}
	if extraPayload != nil {
		body = DeepMergeJSON(body, extraPayload)
	}

	form, err := c.postUpdateWorkPackageForm(ctx, workPackageID, body)
	if err != nil {
		return nil, err
	}
	if validationErrors := ExtractValidationErrors(form); validationErrors != nil {
		return nil, newFormValidationError(form, validationErrors, "update", c.token)
	}
	if dryRun {
		return form, nil
	}

	commitHref, err := c.ResolveCommitHref(form)
	if err != nil {
		return nil, newFormAPIError("No commit link on update form (check permissions or validation).", form, c.token)
	}
	payload, ok := embeddedObject(form, "payload")
	if !ok || len(payload) == 0 {
		return nil, newFormAPIError("Update form missing embedded payload", form, c.token)
	}
	return c.RequestJSON(ctx, http.MethodPatch, commitHref, payload, nil)
}

// ListPortfolios returns one page of portfolios with optional filters.
func (c *Client) ListPortfolios(ctx context.Context, filters any, pagination ...int) (map[string]any, error) {
	return c.listCollection(ctx, "portfolios", 100, filters, pagination)
}

// GetPortfolio returns one portfolio by identifier.
func (c *Client) GetPortfolio(ctx context.Context, portfolioID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("portfolios/"+identifier(portfolioID)), nil, nil)
}

// ListPrograms returns one page of programs with optional filters.
func (c *Client) ListPrograms(ctx context.Context, filters any, pagination ...int) (map[string]any, error) {
	return c.listCollection(ctx, "programs", 100, filters, pagination)
}

// GetProgram returns one program by identifier.
func (c *Client) GetProgram(ctx context.Context, programID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("programs/"+identifier(programID)), nil, nil)
}

// ListLabels returns one page of labels with optional filters.
func (c *Client) ListLabels(ctx context.Context, filters any, pagination ...int) (map[string]any, error) {
	return c.listCollection(ctx, "labels", 100, filters, pagination)
}

// GetLabel returns one label by identifier.
func (c *Client) GetLabel(ctx context.Context, labelID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("labels/"+identifier(labelID)), nil, nil)
}

// GetCustomField returns one custom field by identifier.
func (c *Client) GetCustomField(ctx context.Context, customFieldID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("custom_fields/"+identifier(customFieldID)), nil, nil)
}

// ListCustomFieldItems returns items for a hierarchical custom field with
// optional parent, depth, and JSON-encoded filters query parameters.
func (c *Client) ListCustomFieldItems(ctx context.Context, customFieldID any, parent *int, depth *int, filters any) (map[string]any, error) {
	var params url.Values
	hasF := hasFilters(filters)
	if parent != nil || depth != nil || hasF {
		params = url.Values{}
		if parent != nil {
			params.Set("parent", strconv.Itoa(*parent))
		}
		if depth != nil {
			params.Set("depth", strconv.Itoa(*depth))
		}
		if hasF {
			encoded, err := json.Marshal(filters)
			if err != nil {
				return nil, err
			}
			params.Set("filters", string(encoded))
		}
	}
	path := "custom_fields/" + identifier(customFieldID) + "/items"
	return c.RequestJSON(ctx, "GET", c.endpoint(path), nil, params)
}

// GetCustomFieldItem returns one custom field item by identifier.
func (c *Client) GetCustomFieldItem(ctx context.Context, itemID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("custom_field_items/"+identifier(itemID)), nil, nil)
}

// GetCustomOption returns one custom option by identifier.
func (c *Client) GetCustomOption(ctx context.Context, optionID any) (map[string]any, error) {
	return c.RequestJSON(ctx, "GET", c.endpoint("custom_options/"+identifier(optionID)), nil, nil)
}

func (c *Client) listCollection(ctx context.Context, resource string, defaultPageSize int, filters any, pagination []int) (map[string]any, error) {
	pageSize, offset := paginationDefaults(pagination, defaultPageSize, 1)
	params, err := collectionParams(pageSize, offset, filters)
	if err != nil {
		return nil, err
	}
	return c.RequestJSON(ctx, "GET", c.endpoint(resource), nil, params)
}

func (c *Client) endpoint(path string) string {
	return strings.TrimRight(c.cfg.APIV3Root, "/") + "/" + strings.TrimLeft(path, "/")
}

func identifier(value any) string {
	return fmt.Sprint(value)
}

func isNonEmptyID(value any) bool {
	return value != nil && strings.TrimSpace(identifier(value)) != ""
}

func paginationDefaults(pagination []int, defaultPageSize, defaultOffset int) (int, int) {
	pageSize, offset := defaultPageSize, defaultOffset
	if len(pagination) > 0 {
		pageSize = pagination[0]
	}
	if len(pagination) > 1 {
		offset = pagination[1]
	}
	return pageSize, offset
}

func hasFilters(filters any) bool {
	if filters == nil {
		return false
	}
	v := reflect.ValueOf(filters)
	switch v.Kind() {
	case reflect.Slice, reflect.Map, reflect.Ptr:
		return !v.IsNil()
	default:
		return true
	}
}

// collectionParams encodes the OpenProject collection conventions shared by
// endpoint groups. Filters are serialized as one JSON query value.
func collectionParams(pageSize, offset int, filters any) (url.Values, error) {
	params := url.Values{}
	params.Set("pageSize", strconv.Itoa(pageSize))
	params.Set("offset", strconv.Itoa(offset))
	if hasFilters(filters) {
		encoded, err := json.Marshal(filters)
		if err != nil {
			return nil, err
		}
		params.Set("filters", string(encoded))
	}
	return params, nil
}
