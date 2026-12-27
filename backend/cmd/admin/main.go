// Command admin performs local operator tasks. Only successful key issuance writes stdout.
package main

import (
	"context"
	"fmt"
	"os"
	"rowcraft/internal/studio"
	"time"
)

func main() {
	if !run(os.Args[1:]) {
		fmt.Fprintln(os.Stderr, "Admin operation failed. Check database, migration state, usernames and command.")
		fmt.Fprintln(os.Stderr, "Usage: admin migrate | create USER | rotate USER | role OWNER USER reader|editor|none")
		os.Exit(1)
	}
}

func run(args []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := studio.Open(ctx, os.Getenv("ROWCRAFT_DATABASE_URL"))
	if err != nil {
		return false
	}
	defer store.Close()
	switch {
	case len(args) == 1 && args[0] == "migrate":
		return store.Migrate(ctx) == nil
	case len(args) == 2 && (args[0] == "create" || args[0] == "rotate"):
		key, err := store.Provision(ctx, args[1], args[0] == "rotate")
		if err != nil {
			return false
		}
		fmt.Println(key)
		return true
	case len(args) == 4 && args[0] == "role":
		return store.SetRole(ctx, args[1], args[2], args[3]) == nil
	}
	return false
}
