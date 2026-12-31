//go:build linux || darwin

// Command containerhelper is what the app copies into a container. It takes
// "serve", "version" to show that it can run there, or "connect" and a socket, which
// connects a coding agent to the app.
package main

import (
	"fmt"
	"os"

	"github.com/FleetingEcho/lazygitGo/internal/containerhelper"
)

func main() {
	switch {
	case len(os.Args) == 2 && os.Args[1] == "version":
		fmt.Println("lazygitgo-helper 1")
	case len(os.Args) == 2 && os.Args[1] == "serve":
		if err := containerhelper.Serve(containerhelper.Stdio(os.Stdin, os.Stdout)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case len(os.Args) == 3 && os.Args[1] == "connect":
		if err := containerhelper.Connect(os.Args[2], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "lazygitGo: the app is not connected")
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: lazygitgo-helper serve|version|connect SOCKET")
		os.Exit(2)
	}
}
