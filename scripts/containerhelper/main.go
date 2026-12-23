// Command containerhelper builds the program the app copies into containers,
// for the architectures containers run on, into internal/container/embedded,
// from where the app embeds it. Run it from the repository's root before
// building the app.
package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "containerhelper:", err)
		os.Exit(1)
	}
}

func run() error {
	temporary, err := os.MkdirTemp("", "containerhelper")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	for _, architecture := range []string{"amd64", "arm64"} {
		program := filepath.Join(temporary, architecture)
		build := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", program, "./cmd/containerhelper")
		// The app's own flags, such as its runtime overlay, are not the
		// helper's.
		build.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+architecture, "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
		build.Stdout, build.Stderr = os.Stdout, os.Stderr
		if err := build.Run(); err != nil {
			return fmt.Errorf("build for %s: %w", architecture, err)
		}
		data, err := os.ReadFile(program)
		if err != nil {
			return err
		}
		var packed bytes.Buffer
		writer, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
		if err != nil {
			return err
		}
		if _, err := writer.Write(data); err != nil {
			return err
		}
		if err := writer.Close(); err != nil {
			return err
		}
		name := filepath.Join("internal", "container", "embedded", "helper-linux-"+architecture+".gz")
		if err := os.WriteFile(name, packed.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %d KB\n", name, packed.Len()/1024)
	}
	return nil
}
