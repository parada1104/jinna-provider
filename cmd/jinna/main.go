package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/parada1104/jinna-provider/cmd/jinna/version"
	"github.com/parada1104/jinna-provider/internal/cli"
	"github.com/parada1104/jinna-provider/internal/config"
	localmcp "github.com/parada1104/jinna-provider/internal/mcp"
	"github.com/parada1104/jinna-provider/internal/openproject"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "mcp" {
		os.Exit(runMCP(args[1:], os.Stdin, os.Stdout, os.Stderr, true))
	}
	os.Exit(run(args, os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		printUsage(stdout)
		return 0
	}
	if args[0] == "mcp" {
		return runMCP(args[1:], os.Stdin, stdout, stderr, false)
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Fprintf(stdout, "jinna version %s\n", version.Version)
		if version.Commit != "" {
			fmt.Fprintf(stdout, "commit %s\n", version.Commit)
		}
		if version.BuildDate != "" {
			fmt.Fprintf(stdout, "built %s\n", version.BuildDate)
		}
		return 0
	}
	return cli.Run(args, stdout, stderr)
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: jinna <command>")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  health, whoami  Verify the OpenProject connection")
	fmt.Fprintln(w, "  mcp             Run the local stdio MCP server")
	fmt.Fprintln(w, "  projects        Project commands")
	fmt.Fprintln(w, "  statuses        Status commands")
	fmt.Fprintln(w, "  types, users    Global and project lookup commands")
	fmt.Fprintln(w, "  queries         Saved query commands")
	fmt.Fprintln(w, "  priorities      Priority lookup")
	fmt.Fprintln(w, "  categories      Category lookup")
	fmt.Fprintln(w, "  versions        Global and project version lookup")
	fmt.Fprintln(w, "  time            Time entry commands")
	fmt.Fprintln(w, "  memberships     Membership commands")
	fmt.Fprintln(w, "  portfolios      Portfolio catalog commands")
	fmt.Fprintln(w, "  programs        Program catalog commands")
	fmt.Fprintln(w, "  labels          Label catalog commands")
	fmt.Fprintln(w, "  custom-fields   Custom field catalog commands")
	fmt.Fprintln(w, "  custom-options  Custom option lookup")
	fmt.Fprintln(w, "  revisions       Revision commands")
	fmt.Fprintln(w, "  wp              Work-package commands")
	fmt.Fprintln(w, "  version         Print build version metadata")
	fmt.Fprintln(w, "  help            Show this help")
}

func runMCP(args []string, reader io.Reader, writer, diagnostics io.Writer, processStdio bool) int {
	envFile, help, err := parseMCPArgs(args)
	if err != nil {
		fmt.Fprintf(diagnostics, "usage error: mcp: %v\n", err)
		return 2
	}
	if help {
		fmt.Fprintln(writer, "Usage: jinna mcp [--env-file PATH]")
		return 0
	}

	cfg, err := config.Load(config.LoadOptions{EnvFile: envFile})
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		return 2
	}
	client, err := openproject.NewClient(cfg)
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		return 2
	}
	defer client.Close()

	server := localmcp.NewServer(client, diagnostics)
	if processStdio {
		err = server.Run(context.Background())
	} else {
		err = server.RunIO(context.Background(), reader, writer)
	}
	if err != nil {
		fmt.Fprintf(diagnostics, "MCP server error: %v\n", err)
		return 1
	}
	return 0
}

func parseMCPArgs(args []string) (envFile string, help bool, err error) {
	for i := 0; i < len(args); i++ {
		token := args[i]
		switch {
		case token == "-h" || token == "--help":
			help = true
		case token == "--env-file":
			if i+1 >= len(args) || args[i+1] == "" {
				return "", false, fmt.Errorf("--env-file requires a path")
			}
			i++
			envFile = args[i]
		case strings.HasPrefix(token, "--env-file="):
			envFile = strings.TrimPrefix(token, "--env-file=")
			if envFile == "" {
				return "", false, fmt.Errorf("--env-file requires a path")
			}
		default:
			return "", false, fmt.Errorf("unknown option %q", token)
		}
	}
	return envFile, help, nil
}
