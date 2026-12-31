package main

import (
	"context"
	"fmt"
	"time"

	"github.com/elhenro/bee/internal/update"
)

// runUpdate installs the latest bee from upstream main via the installer
// script. Updates are never applied automatically inside the TUI; this is the
// explicit command the update notice points at.
func runUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	out, err := update.ApplyFor(ctx, "", "")
	if len(out) > 0 {
		fmt.Print(string(out))
	}
	if err != nil {
		exitf(1, "bee update failed: %v\ntry manually: %s", err, update.InstallCommandFor("", ""))
	}
	fmt.Println("bee updated — restart to use the new version")
}
