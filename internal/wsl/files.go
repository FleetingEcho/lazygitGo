package wsl

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// Reading a file through the WSL share takes several round trips to the
// distribution, so many files are read there in one command instead.

// File is what a file of a distribution looks like from Windows.
type File struct {
	Size    int64
	ModTime time.Time
}

// modTime rounds a time up to the 100ns that Windows sees, as the share
// does, so it compares equal to what os.Stat says through it.
func modTime(t time.Time) time.Time {
	return t.Add(100*time.Nanosecond - 1).Truncate(100 * time.Nanosecond)
}

// shellBatch is the most files handled on a running shell. Its answer is
// held whole, while a larger batch, as when an index is built, is streamed by a
// command of its own, where the start costs little beside the work.
const shellBatch = 256

// diagnosticLimit is how much of what a failing command said is kept.
const diagnosticLimit = 32 << 10

// joinNames is names as the commands below read them.
func joinNames(names []string) string {
	var input strings.Builder
	for _, name := range names {
		input.WriteString(name)
		input.WriteByte(0)
	}
	return input.String()
}

// namesInShell runs a command on a running shell with names on its input.
func namesInShell(ctx context.Context, root string, names []string, args ...string) (Result, bool) {
	distro, dir, ok := Location(root)
	if !ok || len(names) > shellBatch {
		return Result{}, false
	}
	return Run(ctx, distro, dir, false, args, joinNames(names))
}

// namesCommand runs a command in root with names on its input.
func namesCommand(ctx context.Context, root string, names []string, args ...string) (*exec.Cmd, error) {
	distro, dir, ok := Location(root)
	if !ok {
		return nil, fmt.Errorf("%s is not inside WSL", root)
	}
	cmd := exec.CommandContext(ctx, "wsl.exe", append([]string{"--distribution", distro, "--cd", dir, "--exec"}, args...)...)
	executil.ConfigureBackgroundCommand(cmd)
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdin = strings.NewReader(joinNames(names))
	return cmd, nil
}

// Stat describes the regular files among names, which are relative to root.
// Links, folders and missing files are left out.
func Stat(ctx context.Context, root string, names []string) (map[string]File, error) {
	files := make(map[string]File, len(names))
	if len(names) == 0 {
		return files, nil
	}
	args := []string{"xargs", "-0", "-r", "stat", "--printf", `%f/%s/%.9Y/%n\0`, "--"}
	// xargs answers 123 when a file was missing; the others are still listed.
	var out []byte
	if result, ran := namesInShell(ctx, root, names, args...); ran && (result.Code == 0 || result.Code == 123) {
		out = result.Stdout
	} else {
		cmd, err := namesCommand(ctx, root, names, args...)
		if err != nil {
			return nil, err
		}
		var diagnostics executil.BoundedOutput
		diagnostics.Limit = diagnosticLimit
		cmd.Stderr = &diagnostics
		out, err = cmd.Output()
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 123) {
			return nil, fmt.Errorf("read files in WSL: %w: %s", err, strings.TrimSpace(diagnostics.String()))
		}
	}
	for record := range bytes.SplitSeq(out, []byte{0}) {
		fields := strings.SplitN(string(record), "/", 4)
		if len(fields) != 4 {
			continue
		}
		mode, modeErr := strconv.ParseUint(fields[0], 16, 32)
		size, sizeErr := strconv.ParseInt(fields[1], 10, 64)
		seconds, fraction, _ := strings.Cut(fields[2], ".")
		sec, secErr := strconv.ParseInt(seconds, 10, 64)
		nanos, nanoErr := strconv.ParseInt(fraction, 10, 64)
		if modeErr != nil || sizeErr != nil || secErr != nil || nanoErr != nil || mode&0xf000 != 0x8000 {
			continue
		}
		files[fields[3]] = File{Size: size, ModTime: modTime(time.Unix(sec, nanos))}
	}
	return files, nil
}

// ReadFiles hands each the contents of the regular files among names, as one
// stream. The caller leaves out files too large to hold.
func ReadFiles(ctx context.Context, root string, names []string, each func(name string, file File, data []byte) error) error {
	if len(names) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	args := []string{"tar", "--create", "--format=posix", "--no-recursion",
		"--hard-dereference", "--ignore-failed-read", "--null", "--files-from=-", "--file=-"}
	// tar answers 1 when a file changed while it was read.
	if result, ran := namesInShell(ctx, root, names, args...); ran && (result.Code == 0 || result.Code == 1) {
		if err := readArchive(tar.NewReader(bytes.NewReader(result.Stdout)), each); err != nil {
			return err
		}
		return ctx.Err()
	}
	cmd, err := namesCommand(ctx, root, names, args...)
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var diagnostics executil.BoundedOutput
	diagnostics.Limit = diagnosticLimit
	cmd.Stderr = &diagnostics
	if err := cmd.Start(); err != nil {
		return err
	}
	stop := func(err error) error {
		cancel()
		_ = cmd.Wait()
		return err
	}
	if err := readArchive(tar.NewReader(out), each); err != nil {
		return stop(fmt.Errorf("%w: %s", err, strings.TrimSpace(diagnostics.String())))
	}
	_, _ = io.Copy(io.Discard, out)
	var exit *exec.ExitError
	if err := cmd.Wait(); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return fmt.Errorf("read files in WSL: %w: %s", err, strings.TrimSpace(diagnostics.String()))
	}
	return ctx.Err()
}

func readArchive(archive *tar.Reader, each func(name string, file File, data []byte) error) error {
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read files in WSL: %w", err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		data := make([]byte, header.Size)
		if _, err := io.ReadFull(archive, data); err != nil {
			return err
		}
		if err := each(header.Name, File{Size: header.Size, ModTime: modTime(header.ModTime)}, data); err != nil {
			return err
		}
	}
}
