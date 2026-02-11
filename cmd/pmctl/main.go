// Package main provides the entry point for the pmctl CLI tool.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("pmctl - Permission Mongo CLI")
	fmt.Println("Version: 0.1.0")

	// TODO: Parse command line arguments
	// TODO: Implement subcommands (schema, role, permission, etc.)

	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}

	// Placeholder for command routing
	return nil
}

func printUsage() {
	fmt.Print(`
Usage: pmctl <command> [options]

Commands:
  schema     Manage collection schemas
  role       Manage roles
  permission Manage permissions
  audit      Query audit logs
  cache      Manage cache

Run 'pmctl <command> --help' for more information on a command.
`)
}
