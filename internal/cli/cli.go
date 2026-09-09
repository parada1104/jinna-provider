// Package cli implements the jinna command parser and its boundary to the
// shared OpenProject client. It deliberately keeps URL construction and HTTP
// behavior in internal/openproject.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/parada1104/jinna-provider/internal/config"
	"github.com/parada1104/jinna-provider/internal/openproject"
)

// UsageError identifies an invalid command line. Run reports it as exit code 2
// and creates no configuration or HTTP client.
type UsageError struct{ Message string }

func (e *UsageError) Error() string {
	if e == nil || e.Message == "" {
		return "invalid command line"
	}
	return e.Message
}

// Command is the validated, endpoint-independent representation of one leaf
// command. String identifiers remain strings where the Python client accepted
// project identifiers; resource IDs use integers as in the reference parser.
type Command struct {
	Name    string
	EnvFile string
	JSON    bool
	Help    bool

	Project  string
	ID       int
	User     int
	To       int
	Relation int
	Type     string
	Text     string

	PageSize int
	Offset   int
	Filters  []any

	TypeID      int
	Subject     *string
	Description *string
	StatusID    *int
	StatusHref  *string
	MergeJSON   map[string]any
	DryRun      bool

	projectSet     bool
	typeIDSet      bool
	subjectSet     bool
	descriptionSet bool
	statusIDSet    bool
	statusHrefSet  bool
	userSet        bool
	toSet          bool
	typeSet        bool
	relationSet    bool
}

// Parse validates the command grammar without loading configuration or making
// a request. In particular, JSON filters and merge payloads are parsed here.
func Parse(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{}, usage("a command is required")
	}
	group, rest := args[0], args[1:]
	switch group {
	case "health", "whoami":
		return parseLeaf(group, rest, nil, func(command Command, positional []string) (Command, error) {
			return command, requireNoPositionals(positional)
		})
	case "projects":
		return parseProjects(rest)
	case "statuses":
		return parseSimpleGroup("statuses", "list", rest)
	case "types":
		return parseProjectList("types list", rest)
	case "users":
		return parseProjectList("users list", rest)
	case "queries":
		return parseQueries(rest)
	case "priorities":
		return parseSimpleGroup("priorities", "list", rest)
	case "categories":
		return parseProjectList("categories list", rest)
	case "versions":
		return parseProjectList("versions list", rest)
	case "time":
		return parseTime(rest)
	case "memberships":
		return parseMemberships(rest)
	case "render":
		return parseRender(rest)
	case "revisions":
		if len(rest) == 0 || rest[0] != "show" {
			return Command{}, usage("revisions requires subcommand %q", "show")
		}
		return parseIDCommand("revisions show", "show", rest[1:])
	case "wp":
		return parseWorkPackage(rest)
	default:
		return Command{}, usage("unknown command %q", group)
	}
}

// Run parses, configures, and dispatches one command. A usage error is returned
// before config.Load, so malformed invocations cannot make an HTTP request.
func Run(args []string, stdout, stderr io.Writer) int {
	command, err := Parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "usage error: %v\n", err)
		return 2
	}
	if command.Help {
		fmt.Fprintf(stdout, "Usage: jinna %s [options]\n", command.Name)
		return 0
	}

	cfg, err := config.Load(config.LoadOptions{EnvFile: command.EnvFile})
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}
	client, err := openproject.NewClient(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}
	defer client.Close()

	result, err := dispatch(context.Background(), client, command)
	if err != nil {
		return writeRunError(stderr, err)
	}
	if err := renderResult(command, result, stdout); err != nil {
		fmt.Fprintf(stderr, "output error: %v\n", err)
		return 1
	}
	return 0
}

func usage(format string, args ...any) error {
	return &UsageError{Message: fmt.Sprintf(format, args...)}
}

type option struct {
	value bool
	set   func(string) error
}

func commonOptions(command *Command) map[string]option {
	return map[string]option{
		"help": {set: func(string) error {
			command.Help = true
			return nil
		}},
		"env-file": {value: true, set: func(value string) error {
			if value == "" {
				return errors.New("--env-file requires a path")
			}
			command.EnvFile = value
			return nil
		}},
		"json": {set: func(string) error {
			command.JSON = true
			return nil
		}},
	}
}

func addPaginationOptions(options map[string]option, command *Command, pageSize, offset int) {
	command.PageSize, command.Offset = pageSize, offset
	options["page-size"] = option{value: true, set: func(value string) error {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("--page-size must be an integer")
		}
		command.PageSize = parsed
		return nil
	}}
	options["offset"] = option{value: true, set: func(value string) error {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("--offset must be an integer")
		}
		command.Offset = parsed
		return nil
	}}
}

func addProjectOption(options map[string]option, command *Command) {
	options["project"] = option{value: true, set: func(value string) error {
		command.Project, command.projectSet = value, true
		return nil
	}}
}

func addFiltersOption(options map[string]option, command *Command) {
	options["filters"] = option{value: true, set: func(value string) error {
		filters, err := parseFilters(value)
		if err != nil {
			return err
		}
		command.Filters = filters
		return nil
	}}
}

func addMergeOptions(options map[string]option, command *Command) {
	options["merge-json"] = option{value: true, set: func(value string) error {
		payload, err := parseMergeJSON(value)
		if err != nil {
			return err
		}
		command.MergeJSON = payload
		return nil
	}}
	options["dry-run"] = option{set: func(string) error {
		command.DryRun = true
		return nil
	}}
}

func parseLeaf(name string, args []string, configure func(map[string]option, *Command), validate func(Command, []string) (Command, error)) (Command, error) {
	command := Command{Name: name}
	options := commonOptions(&command)
	if configure != nil {
		configure(options, &command)
	}
	positional, err := scanOptions(args, options)
	if err != nil {
		return Command{}, usage("%s: %v", name, err)
	}
	if command.Help {
		return command, nil
	}
	command, err = validate(command, positional)
	if err != nil {
		return Command{}, usage("%s: %v", name, err)
	}
	return command, nil
}

func parseSimpleGroup(group, leaf string, args []string) (Command, error) {
	if len(args) == 0 || args[0] != leaf {
		return Command{}, usage("%s requires subcommand %q", group, leaf)
	}
	return parseLeaf(group+" "+leaf, args[1:], nil, func(command Command, positional []string) (Command, error) {
		return command, requireNoPositionals(positional)
	})
}

func parseProjects(args []string) (Command, error) {
	if len(args) == 0 || args[0] != "list" {
		return Command{}, usage("projects requires subcommand %q", "list")
	}
	return parseLeaf("projects list", args[1:], func(options map[string]option, command *Command) {
		addPaginationOptions(options, command, 100, 1)
	}, func(command Command, positional []string) (Command, error) {
		return command, requireNoPositionals(positional)
	})
}

func parseProjectList(name string, args []string) (Command, error) {
	parts := strings.SplitN(name, " ", 2)
	if len(args) == 0 || args[0] != parts[1] {
		return Command{}, usage("%s requires subcommand %q", parts[0], parts[1])
	}
	return parseLeaf(name, args[1:], func(options map[string]option, command *Command) {
		addProjectOption(options, command)
	}, func(command Command, positional []string) (Command, error) {
		if err := requireNoPositionals(positional); err != nil {
			return command, err
		}
		if !command.projectSet || command.Project == "" {
			return command, errors.New("--project is required")
		}
		return command, nil
	})
}

func parseQueries(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{}, usage("queries requires subcommand list, show, or default")
	}
	switch args[0] {
	case "list":
		return parseLeaf("queries list", args[1:], func(options map[string]option, command *Command) {
			addProjectOption(options, command)
			addPaginationOptions(options, command, 50, 1)
		}, func(command Command, positional []string) (Command, error) {
			return command, requireNoPositionals(positional)
		})
	case "show":
		return parseIDCommand("queries show", "show", args[1:])
	case "default":
		return parseLeaf("queries default", args[1:], func(options map[string]option, command *Command) {
			addProjectOption(options, command)
		}, func(command Command, positional []string) (Command, error) {
			return command, requireNoPositionals(positional)
		})
	default:
		return Command{}, usage("unknown queries subcommand %q", args[0])
	}
}

func parseIDCommand(name, leaf string, args []string) (Command, error) {
	return parseLeaf(name, args, nil, func(command Command, positional []string) (Command, error) {
		if len(positional) != 1 {
			return command, fmt.Errorf("%s requires one numeric ID", leaf)
		}
		id, err := strconv.Atoi(positional[0])
		if err != nil {
			return command, errors.New("ID must be an integer")
		}
		command.ID = id
		return command, nil
	})
}

func parseTime(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{}, usage("time requires subcommand list or show")
	}
	switch args[0] {
	case "list":
		return parseLeaf("time list", args[1:], func(options map[string]option, command *Command) {
			addPaginationOptions(options, command, 50, 1)
			addFiltersOption(options, command)
		}, func(command Command, positional []string) (Command, error) {
			return command, requireNoPositionals(positional)
		})
	case "show":
		return parseIDCommand("time show", "show", args[1:])
	default:
		return Command{}, usage("unknown time subcommand %q", args[0])
	}
}

func parseMemberships(args []string) (Command, error) {
	if len(args) == 0 || args[0] != "list" {
		return Command{}, usage("memberships requires subcommand %q", "list")
	}
	return parseLeaf("memberships list", args[1:], func(options map[string]option, command *Command) {
		addProjectOption(options, command)
		addPaginationOptions(options, command, 100, 1)
	}, func(command Command, positional []string) (Command, error) {
		return command, requireNoPositionals(positional)
	})
}

func parseRender(args []string) (Command, error) {
	if len(args) == 0 || args[0] != "markdown" {
		return Command{}, usage("render requires subcommand %q", "markdown")
	}
	return parseLeaf("render markdown", args[1:], func(options map[string]option, command *Command) {
		options["text"] = option{value: true, set: func(value string) error { command.Text = value; return nil }}
	}, func(command Command, positional []string) (Command, error) {
		if err := requireNoPositionals(positional); err != nil {
			return command, err
		}
		if command.Text == "" {
			return command, errors.New("--text is required")
		}
		return command, nil
	})
}

func parseWorkPackage(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{}, usage("wp requires a subcommand")
	}
	switch args[0] {
	case "list":
		return parseLeaf("wp list", args[1:], func(options map[string]option, command *Command) {
			addProjectOption(options, command)
			addPaginationOptions(options, command, 50, 1)
			addFiltersOption(options, command)
		}, func(command Command, positional []string) (Command, error) {
			if err := requireNoPositionals(positional); err != nil {
				return command, err
			}
			if !command.projectSet || command.Project == "" {
				return command, errors.New("--project is required")
			}
			return command, nil
		})
	case "show":
		return parseIDCommand("wp show", "show", args[1:])
	case "activities", "available-projects", "relation-candidates", "available-watchers", "revisions":
		return parseWPCollection(args[0], args[1:])
	case "watchers":
		return parseWatchers(args[1:])
	case "relations":
		return parseRelations(args[1:])
	case "form-dump-create":
		return parseFormDump(args[1:])
	case "create":
		return parseCreate(args[1:])
	case "update":
		return parseUpdate(args[1:])
	default:
		return Command{}, usage("unknown wp subcommand %q", args[0])
	}
}

func parseWPCollection(name string, args []string) (Command, error) {
	return parseLeaf("wp "+name, args, func(options map[string]option, command *Command) {
		addPaginationOptions(options, command, 50, 1)
		if name == "activities" || name == "revisions" {
			command.PageSize = 30
		}
	}, func(command Command, positional []string) (Command, error) {
		if len(positional) != 1 {
			return command, errors.New("requires one numeric ID")
		}
		id, err := strconv.Atoi(positional[0])
		if err != nil {
			return command, errors.New("ID must be an integer")
		}
		command.ID = id
		return command, nil
	})
}

func parseWatchers(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{}, usage("wp watchers requires list, add, or remove")
	}
	name := "wp watchers " + args[0]
	switch args[0] {
	case "list":
		return parseIDCommand(name, "list", args[1:])
	case "add", "remove":
		return parseLeaf(name, args[1:], func(options map[string]option, command *Command) {
			options["user"] = option{value: true, set: func(value string) error {
				parsed, err := strconv.Atoi(value)
				if err != nil {
					return errors.New("--user must be an integer")
				}
				command.User = parsed
				command.userSet = true
				return nil
			}}
		}, func(command Command, positional []string) (Command, error) {
			if len(positional) != 1 {
				return command, errors.New("requires one numeric ID")
			}
			id, err := strconv.Atoi(positional[0])
			if err != nil {
				return command, errors.New("ID must be an integer")
			}
			command.ID = id
			if !command.userSet {
				return command, errors.New("--user is required")
			}
			return command, nil
		})
	default:
		return Command{}, usage("unknown wp watchers subcommand %q", args[0])
	}
}

func parseRelations(args []string) (Command, error) {
	if len(args) == 0 {
		return Command{}, usage("wp relations requires list, add, or remove")
	}
	name := "wp relations " + args[0]
	switch args[0] {
	case "list":
		return parseIDCommand(name, "list", args[1:])
	case "add":
		return parseLeaf(name, args[1:], func(options map[string]option, command *Command) {
			options["to"] = option{value: true, set: func(value string) error {
				parsed, err := strconv.Atoi(value)
				if err != nil {
					return errors.New("--to must be an integer")
				}
				command.To = parsed
				command.toSet = true
				return nil
			}}
			options["type"] = option{value: true, set: func(value string) error { command.Type = value; command.typeSet = true; return nil }}
		}, func(command Command, positional []string) (Command, error) {
			if len(positional) != 1 {
				return command, errors.New("requires one numeric ID")
			}
			id, err := strconv.Atoi(positional[0])
			if err != nil {
				return command, errors.New("ID must be an integer")
			}
			command.ID = id
			if !command.toSet {
				return command, errors.New("--to is required")
			}
			if !command.typeSet || command.Type == "" {
				return command, errors.New("--type is required")
			}
			return command, nil
		})
	case "remove":
		return parseLeaf(name, args[1:], func(options map[string]option, command *Command) {
			options["relation"] = option{value: true, set: func(value string) error {
				parsed, err := strconv.Atoi(value)
				if err != nil {
					return errors.New("--relation must be an integer")
				}
				command.Relation = parsed
				command.relationSet = true
				return nil
			}}
		}, func(command Command, positional []string) (Command, error) {
			if err := requireNoPositionals(positional); err != nil {
				return command, err
			}
			if !command.relationSet {
				return command, errors.New("--relation is required")
			}
			return command, nil
		})
	default:
		return Command{}, usage("unknown wp relations subcommand %q", args[0])
	}
}

func parseFormDump(args []string) (Command, error) {
	return parseLeaf("wp form-dump-create", args, func(options map[string]option, command *Command) {
		addProjectOption(options, command)
		addMergeOptions(options, command)
	}, func(command Command, positional []string) (Command, error) {
		if err := requireNoPositionals(positional); err != nil {
			return command, err
		}
		if !command.projectSet || command.Project == "" {
			return command, errors.New("--project is required")
		}
		return command, nil
	})
}

func parseCreate(args []string) (Command, error) {
	return parseLeaf("wp create", args, func(options map[string]option, command *Command) {
		addProjectOption(options, command)
		addMergeOptions(options, command)
		options["type-id"] = option{value: true, set: func(value string) error {
			parsed, err := strconv.Atoi(value)
			if err != nil {
				return errors.New("--type-id must be an integer")
			}
			command.TypeID, command.typeIDSet = parsed, true
			return nil
		}}
		options["subject"] = option{value: true, set: func(value string) error { command.Subject, command.subjectSet = &value, true; return nil }}
		options["description"] = option{value: true, set: func(value string) error { command.Description, command.descriptionSet = &value, true; return nil }}
	}, func(command Command, positional []string) (Command, error) {
		if err := requireNoPositionals(positional); err != nil {
			return command, err
		}
		if !command.projectSet || command.Project == "" {
			return command, errors.New("--project is required")
		}
		if !command.typeIDSet {
			return command, errors.New("--type-id is required")
		}
		if !command.subjectSet {
			return command, errors.New("--subject is required")
		}
		return command, nil
	})
}

func parseUpdate(args []string) (Command, error) {
	return parseLeaf("wp update", args, func(options map[string]option, command *Command) {
		addMergeOptions(options, command)
		options["subject"] = option{value: true, set: func(value string) error { command.Subject, command.subjectSet = &value, true; return nil }}
		options["description"] = option{value: true, set: func(value string) error { command.Description, command.descriptionSet = &value, true; return nil }}
		options["status-id"] = option{value: true, set: func(value string) error {
			parsed, err := strconv.Atoi(value)
			if err != nil {
				return errors.New("--status-id must be an integer")
			}
			command.StatusID, command.statusIDSet = &parsed, true
			return nil
		}}
		options["status-href"] = option{value: true, set: func(value string) error { command.StatusHref, command.statusHrefSet = &value, true; return nil }}
	}, func(command Command, positional []string) (Command, error) {
		if len(positional) != 1 {
			return command, errors.New("requires one numeric ID")
		}
		id, err := strconv.Atoi(positional[0])
		if err != nil {
			return command, errors.New("ID must be an integer")
		}
		command.ID = id
		if !command.subjectSet && !command.descriptionSet && !command.statusIDSet && !command.statusHrefSet && command.MergeJSON == nil {
			return command, errors.New("provide at least one update option")
		}
		return command, nil
	})
}

func scanOptions(args []string, options map[string]option) ([]string, error) {
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		token := args[i]
		if token == "-h" {
			spec, ok := options["help"]
			if !ok {
				return nil, errors.New("unknown option -h")
			}
			if err := spec.set(""); err != nil {
				return nil, err
			}
			continue
		}
		if token == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(token, "--") || token == "-" {
			positional = append(positional, token)
			continue
		}
		nameValue := strings.TrimPrefix(token, "--")
		name, value, hasValue := strings.Cut(nameValue, "=")
		spec, ok := options[name]
		if !ok {
			return nil, fmt.Errorf("unknown option --%s", name)
		}
		if spec.value {
			if !hasValue {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("--%s requires a value", name)
				}
				i++
				value = args[i]
			}
		} else if hasValue {
			return nil, fmt.Errorf("--%s does not accept a value", name)
		}
		if err := spec.set(value); err != nil {
			return nil, err
		}
	}
	return positional, nil
}

func requireNoPositionals(positional []string) error {
	if len(positional) != 0 {
		return fmt.Errorf("unexpected argument %q", positional[0])
	}
	return nil
}

func parseFilters(raw string) ([]any, error) {
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return nil, fmt.Errorf("invalid --filters: %w", err)
	}
	filters, ok := value.([]any)
	if !ok {
		return nil, errors.New("--filters must be a JSON array")
	}
	return filters, nil
}

func parseMergeJSON(raw string) (map[string]any, error) {
	text := raw
	if strings.HasPrefix(raw, "@") {
		data, err := os.ReadFile(strings.TrimPrefix(raw, "@"))
		if err != nil {
			return nil, fmt.Errorf("invalid --merge-json: %w", err)
		}
		text = string(data)
	}
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return nil, fmt.Errorf("invalid --merge-json: %w", err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("--merge-json must be a JSON object")
	}
	return object, nil
}

func writeJSON(writer io.Writer, value map[string]any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func writeRunError(writer io.Writer, err error) int {
	var configErr *config.ConfigError
	var apiErr *openproject.APIError
	var transportErr *openproject.TransportError
	var validationErr *openproject.ValidationError
	switch {
	case errors.As(err, &configErr):
		fmt.Fprintf(writer, "Configuration error: %v\n", err)
		return 2
	case errors.As(err, &apiErr):
		fmt.Fprintf(writer, "API error: %v\n", err)
		return 1
	case errors.As(err, &transportErr):
		fmt.Fprintf(writer, "Network error: %v\n", err)
		return 1
	case errors.As(err, &validationErr):
		fmt.Fprintf(writer, "Validation error: %v\n", err)
		return 1
	default:
		fmt.Fprintf(writer, "Error: %v\n", err)
		return 1
	}
}

func renderResult(command Command, data map[string]any, writer io.Writer) error {
	if command.JSON {
		return writeJSON(writer, data)
	}
	switch command.Name {
	case "health", "whoami":
		fmt.Fprintf(writer, "Authenticated as: %s (id=%s)\n", valueOr(data, "name", valueOr(data, "login", "?")), valueOr(data, "id", "?"))
	case "projects list":
		renderProjects(writer, data)
	case "statuses list":
		renderNamedCollection(writer, data, "Statuses", func(item map[string]any) string { return row(item, "id", "name") })
	case "types list":
		renderNamedCollection(writer, data, "Types in project "+command.Project, func(item map[string]any) string { return row(item, "id", "name") })
	case "users list":
		renderUsers(writer, data, "Assignable users in project "+command.Project)
	case "queries list":
		scope := "global"
		if command.Project != "" {
			scope = "project " + command.Project
		}
		renderNamedCollectionTotal(writer, data, "Queries ("+scope+",", func(item map[string]any) string { return row(item, "id", "name") })
	case "queries show", "queries default":
		renderFields(writer, data, "id", "name", "public")
	case "priorities list":
		renderNamedCollection(writer, data, "Priorities", func(item map[string]any) string { return row(item, "id", "name") })
	case "categories list":
		renderNamedCollection(writer, data, "Categories in project "+command.Project, func(item map[string]any) string { return row(item, "id", "name") })
	case "versions list":
		renderNamedCollection(writer, data, "Versions in project "+command.Project, func(item map[string]any) string { return row(item, "id", "name", "status") })
	case "time list":
		renderNamedCollectionTotal(writer, data, "Time entries", func(item map[string]any) string { return row(item, "id", "hours", "spentOn") })
	case "time show":
		renderFields(writer, data, "id", "hours", "spentOn")
	case "memberships list":
		renderNamedCollectionTotal(writer, data, "Memberships", func(item map[string]any) string { return row(item, "id") })
	case "render markdown":
		if html := valueOr(data, "html", ""); html != "" {
			fmt.Fprintln(writer, html)
		} else {
			return writeJSON(writer, data)
		}
	case "revisions show":
		renderFields(writer, data, "id", "createdAt", "_type")
	case "wp list":
		renderNamedCollectionTotal(writer, data, "Work packages in project "+command.Project, workPackageRow)
	case "wp show":
		renderWorkPackage(writer, data)
	case "wp activities":
		renderNamedCollectionTotal(writer, data, "Activities for work package "+strconv.Itoa(command.ID), activityRow)
	case "wp available-projects":
		renderNamedCollectionTotal(writer, data, "Available projects for work package "+strconv.Itoa(command.ID), func(item map[string]any) string { return row(item, "id", "identifier", "name") })
	case "wp relation-candidates":
		renderNamedCollectionTotal(writer, data, "Relation candidates for work package "+strconv.Itoa(command.ID), workPackageRow)
	case "wp available-watchers":
		renderNamedCollectionTotal(writer, data, "Available watchers for work package "+strconv.Itoa(command.ID), func(item map[string]any) string { return row(item, "id", "name") })
	case "wp revisions":
		renderNamedCollectionTotal(writer, data, "Revisions for work package "+strconv.Itoa(command.ID), func(item map[string]any) string { return row(item, "id", "createdAt") })
	case "wp watchers list":
		renderNamedCollection(writer, data, "Watchers for work package "+strconv.Itoa(command.ID), func(item map[string]any) string { return row(item, "id", "name") })
	case "wp watchers add":
		fmt.Fprintf(writer, "Added watcher user=%d to work package %d\n", command.User, command.ID)
	case "wp watchers remove":
		fmt.Fprintf(writer, "Removed watcher user=%d from work package %d\n", command.User, command.ID)
	case "wp relations list":
		renderNamedCollection(writer, data, "Relations for work package "+strconv.Itoa(command.ID), relationRow)
	case "wp relations add":
		fmt.Fprintf(writer, "Added relation on work package %d: %s -> %d\n", command.ID, command.Type, command.To)
	case "wp relations remove":
		fmt.Fprintf(writer, "Removed relation id=%d\n", command.Relation)
	case "wp form-dump-create":
		renderFormSummary(writer, "Create", data)
	case "wp create":
		if command.DryRun {
			renderFormSummary(writer, "Create", data)
		} else {
			fmt.Fprintf(writer, "Created work package id=%s subject=%q\n", valueOr(data, "id", "?"), valueOr(data, "subject", ""))
		}
	case "wp update":
		if command.DryRun {
			renderFormSummary(writer, "Update", data)
		} else {
			fmt.Fprintf(writer, "Updated work package id=%s lockVersion=%s\n", valueOr(data, "id", "?"), valueOr(data, "lockVersion", "?"))
		}
	default:
		return writeJSON(writer, data)
	}
	return nil
}

func renderProjects(writer io.Writer, data map[string]any) {
	renderNamedCollectionTotal(writer, data, "Projects", func(item map[string]any) string { return row(item, "id", "identifier", "name") })
}

func renderNamedCollection(writer io.Writer, data map[string]any, title string, renderRow func(map[string]any) string) {
	renderCollection(writer, data, title, strconv.Itoa(len(collectionElements(data))), renderRow)
}

func renderNamedCollectionTotal(writer io.Writer, data map[string]any, title string, renderRow func(map[string]any) string) {
	if strings.HasSuffix(title, ",") {
		title = strings.TrimSpace(strings.TrimSuffix(title, ","))
		fmt.Fprintf(writer, "%s, total=%s, showing %d):\n", title, totalCollectionCount(data), len(collectionElements(data)))
	} else {
		fmt.Fprintf(writer, "%s (total=%s, showing %d):\n", title, totalCollectionCount(data), len(collectionElements(data)))
	}
	writeCollectionRows(writer, data, renderRow)
}

func renderCollection(writer io.Writer, data map[string]any, title, count string, renderRow func(map[string]any) string) {
	fmt.Fprintf(writer, "%s (%s):\n", title, count)
	writeCollectionRows(writer, data, renderRow)
}

func writeCollectionRows(writer io.Writer, data map[string]any, renderRow func(map[string]any) string) {
	for _, item := range collectionElements(data) {
		fmt.Fprintf(writer, "  %s\n", renderRow(item))
	}
}

func renderUsers(writer io.Writer, data map[string]any, title string) {
	fmt.Fprintf(writer, "%s (total=%s, showing %d):\n", title, totalCollectionCount(data), len(collectionElements(data)))
	for _, item := range collectionElements(data) {
		name := valueOr(item, "name", strings.TrimSpace(valueOr(item, "firstName", "")+" "+valueOr(item, "lastName", "")))
		fmt.Fprintf(writer, "  %s\t%s\t%s\t%s\t%s\n", valueOr(item, "id", "?"), name, valueOr(item, "login", ""), valueOr(item, "email", ""), valueOr(item, "status", ""))
	}
}

func renderFields(writer io.Writer, data map[string]any, fields ...string) {
	for _, field := range fields {
		if value, ok := data[field]; ok {
			fmt.Fprintf(writer, "%s:\t%s\n", field, display(value))
		}
	}
}

func renderWorkPackage(writer io.Writer, data map[string]any) {
	fmt.Fprintf(writer, "id:\t%s\nsubject:\t%s\nlockVersion:\t%s\n", valueOr(data, "id", "?"), valueOr(data, "subject", ""), valueOr(data, "lockVersion", ""))
	if description, ok := data["description"].(map[string]any); ok {
		if raw := valueOr(description, "raw", ""); raw != "" {
			if len(raw) > 200 {
				raw = raw[:200] + "…"
			}
			fmt.Fprintf(writer, "description:\t%s\n", raw)
		}
	}
	if links, ok := data["_links"].(map[string]any); ok {
		for _, relation := range []string{"status", "type", "project", "assignee", "version"} {
			if link, ok := links[relation].(map[string]any); ok && valueOr(link, "title", "") != "" {
				fmt.Fprintf(writer, "%s:\t%s\n", relation, valueOr(link, "title", ""))
			}
		}
	}
}

func renderFormSummary(writer io.Writer, kind string, data map[string]any) {
	embedded, _ := data["_embedded"].(map[string]any)
	validationErrors := 0
	if errors, ok := embedded["validationErrors"].(map[string]any); ok {
		validationErrors = len(errors)
	}
	fmt.Fprintf(writer, "%s form validated. validationErrors=%d\n", kind, validationErrors)
}

func collectionElements(data map[string]any) []map[string]any {
	embedded, ok := data["_embedded"].(map[string]any)
	if !ok {
		return nil
	}
	raw, ok := embedded["elements"].([]any)
	if !ok {
		return nil
	}
	elements := make([]map[string]any, 0, len(raw))
	for _, value := range raw {
		if item, ok := value.(map[string]any); ok {
			elements = append(elements, item)
		}
	}
	return elements
}

func totalCollectionCount(data map[string]any) string {
	if total, ok := data["total"]; ok {
		return display(total)
	}
	return strconv.Itoa(len(collectionElements(data)))
}

func row(item map[string]any, fields ...string) string {
	values := make([]string, 0, len(fields))
	for _, field := range fields {
		values = append(values, valueOr(item, field, ""))
	}
	return strings.Join(values, "\t")
}

func workPackageRow(item map[string]any) string {
	subject := strings.ReplaceAll(valueOr(item, "subject", ""), "\n", " ")
	if len(subject) > 80 {
		subject = subject[:80]
	}
	status := ""
	if links, ok := item["_links"].(map[string]any); ok {
		if link, ok := links["status"].(map[string]any); ok {
			status = valueOr(link, "title", "")
		}
	}
	return strings.Join([]string{valueOr(item, "id", "?"), status, subject}, "\t")
}

func activityRow(item map[string]any) string {
	comment := ""
	if value, ok := item["comment"].(map[string]any); ok {
		comment = valueOr(value, "raw", "")
	}
	comment = strings.ReplaceAll(comment, "\n", " ")
	if len(comment) > 80 {
		comment = comment[:80]
	}
	return strings.Join([]string{valueOr(item, "id", "?"), comment}, "\t")
}

func relationRow(item map[string]any) string {
	toTitle := ""
	if links, ok := item["_links"].(map[string]any); ok {
		if to, ok := links["to"].(map[string]any); ok {
			toTitle = valueOr(to, "title", "")
		}
	}
	return strings.Join([]string{valueOr(item, "id", "?"), valueOr(item, "type", ""), toTitle}, "\t")
}

func valueOr(data map[string]any, key, fallback string) string {
	value, ok := data[key]
	if !ok || value == nil {
		return fallback
	}
	return display(value)
}

func display(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func dispatch(ctx context.Context, client *openproject.Client, command Command) (map[string]any, error) {
	switch command.Name {
	case "health", "whoami":
		return client.GetMe(ctx)
	case "projects list":
		return client.ListProjects(ctx, command.PageSize, command.Offset)
	case "statuses list":
		return client.ListStatuses(ctx)
	case "types list":
		return client.ListTypesForProject(ctx, command.Project)
	case "users list":
		return client.ListAvailableAssignees(ctx, command.Project)
	case "queries list":
		return client.ListQueries(ctx, nullableProject(command.Project), command.PageSize, command.Offset)
	case "queries show":
		return client.GetQuery(ctx, command.ID)
	case "queries default":
		return client.GetDefaultQuery(ctx, nullableProject(command.Project))
	case "priorities list":
		return client.ListPriorities(ctx)
	case "categories list":
		return client.ListCategoriesForProject(ctx, command.Project)
	case "versions list":
		return client.ListVersionsForProject(ctx, command.Project)
	case "time list":
		return client.ListTimeEntries(ctx, command.Filters, command.PageSize, command.Offset)
	case "time show":
		return client.GetTimeEntry(ctx, command.ID)
	case "memberships list":
		return client.ListMemberships(ctx, nullableProject(command.Project), command.PageSize, command.Offset)
	case "render markdown":
		return client.RenderMarkdown(ctx, command.Text)
	case "revisions show":
		return client.GetRevision(ctx, command.ID)
	case "wp list":
		return client.ListWorkPackages(ctx, command.Project, command.Filters, command.PageSize, command.Offset)
	case "wp show":
		return client.GetWorkPackage(ctx, command.ID)
	case "wp activities":
		return client.ListWorkPackageActivities(ctx, command.ID, command.PageSize, command.Offset)
	case "wp available-projects":
		return client.ListWorkPackageAvailableProjects(ctx, command.ID, command.PageSize, command.Offset)
	case "wp relation-candidates":
		return client.ListWorkPackageAvailableRelationCandidates(ctx, command.ID, command.PageSize, command.Offset)
	case "wp available-watchers":
		return client.ListWorkPackageAvailableWatchers(ctx, command.ID, command.PageSize, command.Offset)
	case "wp revisions":
		return client.ListWorkPackageRevisions(ctx, command.ID, command.PageSize, command.Offset)
	case "wp watchers list":
		return client.ListWorkPackageWatchers(ctx, command.ID)
	case "wp watchers add":
		return client.AddWorkPackageWatcher(ctx, command.ID, command.User)
	case "wp watchers remove":
		return client.RemoveWorkPackageWatcher(ctx, command.ID, command.User)
	case "wp relations list":
		return client.ListWorkPackageRelations(ctx, command.ID)
	case "wp relations add":
		return client.AddWorkPackageRelation(ctx, command.ID, command.To, command.Type)
	case "wp relations remove":
		return client.RemoveRelation(ctx, command.Relation)
	case "wp form-dump-create":
		return client.GetCreateWorkPackageForm(ctx, command.Project, command.MergeJSON)
	case "wp create":
		return client.CreateWorkPackage(ctx, command.Project, command.TypeID, dereference(command.Subject), command.Description, command.MergeJSON, command.DryRun)
	case "wp update":
		return client.UpdateWorkPackage(ctx, command.ID, command.Subject, command.Description, nullableInt(command.StatusID), dereference(command.StatusHref), command.MergeJSON, command.DryRun)
	default:
		return nil, fmt.Errorf("unsupported command %q", command.Name)
	}
}

func nullableProject(value string) any {
	if value == "" {
		return nil
	}
	return value
}
func nullableInt(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}
func dereference(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
