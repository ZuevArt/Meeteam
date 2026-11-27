package main

import (
	"log/slog"
	"meeteam/internal/prototype"
	"os"
)

func main() {
	if err := prototype.Serve(nil); err != nil {
		slog.Error("Meeteam stopped", "error", err)
		os.Exit(1)
	}
}
