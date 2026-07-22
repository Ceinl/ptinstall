package app

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Ceinl/ptinstall/internal/release"
)

type releaseClient interface {
	Resolve(context.Context, string) (release.Release, error)
	Install(context.Context, release.Component, string, string) (release.InstallResult, error)
}

type commandRunner func(context.Context, string, []string, io.Reader, io.Writer, io.Writer) error

type App struct {
	client  releaseClient
	version string
	in      io.Reader
	out     io.Writer
	errOut  io.Writer
	run     commandRunner
}

func New(client releaseClient, version string, in io.Reader, out, errOut io.Writer) *App {
	return &App{
		client:  client,
		version: version,
		in:      in,
		out:     out,
		errOut:  errOut,
		run:     runCommand,
	}
}

func (a *App) Run(ctx context.Context, args []string) int {
	// `go run package@version -- args...` passes the separator through to the
	// program. Accept it so both direct binary and go-run invocation styles work.
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		if err := a.interactive(ctx); err != nil {
			if !errors.Is(err, context.Canceled) {
				newUI(a.errOut).failure(err.Error())
			}
			return 1
		}
		return 0
	}

	var err error
	switch args[0] {
	case "pt":
		err = a.runPT(ctx, args[1:])
	case "server":
		err = a.runServer(ctx, args[1:])
	case "doctor":
		err = a.doctor(ctx, args[1:])
	case "version", "--version", "-version":
		fmt.Fprintln(a.out, a.version)
	case "help", "--help", "-h":
		a.usage(a.out)
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(a.errOut, "ptinstall:", err)
		return 1
	}
	return 0
}

func (a *App) runPT(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "install" {
		return errors.New("usage: ptinstall pt install [--version VERSION] [--bin-dir DIR]")
	}
	fs := flag.NewFlagSet("pt install", flag.ContinueOnError)
	fs.SetOutput(a.errOut)
	version := fs.String("version", "latest", "Plumtree release tag or latest")
	binDir := fs.String("bin-dir", "", "installation directory (default: GOBIN/GOPATH/bin)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: ptinstall pt install [--version VERSION] [--bin-dir DIR]")
	}
	destination, err := resolveBinDir(*binDir)
	if err != nil {
		return err
	}
	result, err := a.client.Install(ctx, release.ComponentPT, *version, destination)
	if err != nil {
		return err
	}
	a.printInstalled(result)
	return nil
}

func (a *App) runServer(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: ptinstall server <run|install> [options]")
	}
	switch args[0] {
	case "install":
		return a.installServer(ctx, args[1:])
	case "run":
		return a.runServerForeground(ctx, args[1:])
	default:
		return fmt.Errorf("unknown server command %q", args[0])
	}
}

func (a *App) installServer(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("server install", flag.ContinueOnError)
	fs.SetOutput(a.errOut)
	version := fs.String("version", "latest", "Plumtree release tag or latest")
	binDir := fs.String("bin-dir", "", "installation directory (default: GOBIN/GOPATH/bin)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: ptinstall server install [--version VERSION] [--bin-dir DIR]")
	}
	destination, err := resolveBinDir(*binDir)
	if err != nil {
		return err
	}
	result, err := a.client.Install(ctx, release.ComponentServer, *version, destination)
	if err != nil {
		return err
	}
	a.printInstalled(result)
	return nil
}

func (a *App) runServerForeground(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("server run", flag.ContinueOnError)
	fs.SetOutput(a.errOut)
	version := fs.String("version", "latest", "Plumtree release tag or latest")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cacheDir, err := release.CacheDir(*version)
	if err != nil {
		return err
	}
	result, err := a.client.Install(ctx, release.ComponentServer, *version, cacheDir)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Running Plumtree server %s\n", result.Version)
	return a.run(ctx, result.Path, fs.Args(), a.in, a.out, a.errOut)
}

func (a *App) doctor(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(a.errOut)
	version := fs.String("version", "latest", "Plumtree release tag or latest")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: ptinstall doctor [--version VERSION]")
	}

	u := newUI(a.out)
	u.intro("Plumtree system check")
	u.detail("Installer", a.version)
	u.detail("Platform", runtime.GOOS+"/"+runtime.GOARCH)
	binDir, err := release.DefaultBinDir()
	if err != nil {
		return err
	}
	u.detail("Install directory", displayPath(binDir))
	u.step("Commands")
	for _, name := range []string{"pt", "plumtree-server"} {
		path, err := exec.LookPath(name)
		if err != nil {
			u.detail(name, "not found on PATH")
		} else {
			u.detail(name, path)
		}
	}
	u.step("Release access")
	rel, err := a.client.Resolve(ctx, *version)
	if err != nil {
		return err
	}
	u.detail("Latest", fmt.Sprintf("%s (%d assets)", rel.TagName, len(rel.Assets)))
	u.outro("System check complete")
	return nil
}

func (a *App) interactive(ctx context.Context) error {
	reader := bufio.NewReader(a.in)
	binDir, binDirErr := release.DefaultBinDir()
	u := newUI(a.out)
	u.intro("Plumtree")
	u.detail("Installer", a.version)
	u.detail("System", runtime.GOOS+"/"+runtime.GOARCH)
	if binDirErr == nil {
		u.detail("Install directory", displayPath(binDir))
	}
	u.step("What do you want to do?")
	u.option("1", "Install or update pt", "recommended")
	u.option("2", "Run the server", "foreground")
	u.option("3", "Install the server", "")
	u.option("4", "Check this system", "")
	u.option("q", "Quit", "")
	fmt.Fprintf(a.out, "%s  Choose [1-4, q] %s", u.accent("◆"), u.muted("› "))

	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	fmt.Fprintln(a.out)
	choice := strings.ToLower(strings.TrimSpace(line))
	if choice == "" && errors.Is(err, io.EOF) {
		return nil
	}

	switch choice {
	case "1", "install", "pt":
		u.pending("Installing pt")
		return a.runPT(ctx, []string{"install"})
	case "2", "run":
		u.pending("Starting Plumtree server")
		return a.runServerForeground(ctx, nil)
	case "3", "server":
		u.pending("Installing Plumtree server")
		return a.installServer(ctx, nil)
	case "4", "check", "doctor":
		return a.doctor(ctx, nil)
	case "q", "quit", "exit":
		u.outro("Cancelled")
		return nil
	default:
		return errors.New("choose 1-4, or q to quit")
	}
}

func (a *App) printInstalled(result release.InstallResult) {
	u := newUI(a.out)
	u.success(fmt.Sprintf("Installed %s %s", result.Component, result.Version))
	u.detail("Location", displayPath(result.Path))
	if !pathContains(filepath.Dir(result.Path)) {
		u.outro(fmt.Sprintf("Add %s to PATH", displayPath(filepath.Dir(result.Path))))
	} else {
		u.outro(fmt.Sprintf("Done! Run %s", u.command(release.InstalledName(result.Component)+" --help")))
	}
}

type ui struct {
	w     io.Writer
	color bool
}

func newUI(w io.Writer) ui {
	return ui{w: w, color: supportsColor(w)}
}

func (u ui) intro(title string) {
	fmt.Fprintf(u.w, "\n%s  %s\n%s\n", u.accent("┌"), u.bold(title), u.muted("│"))
}

func (u ui) step(label string) {
	fmt.Fprintf(u.w, "%s\n%s  %s\n%s\n", u.muted("│"), u.accent("◇"), u.bold(label), u.muted("│"))
}

func (u ui) detail(label, value string) {
	fmt.Fprintf(u.w, "%s  %s  %s\n", u.muted("│"), u.muted(label), value)
}

func (u ui) option(key, label, hint string) {
	if hint != "" {
		hint = " " + u.muted("("+hint+")")
	}
	fmt.Fprintf(u.w, "%s  %s  %s%s\n", u.muted("│"), u.accent(key), label, hint)
}

func (u ui) pending(label string) {
	fmt.Fprintf(u.w, "%s\n%s  %s…\n", u.muted("│"), u.accent("◇"), label)
}

func (u ui) success(label string) {
	fmt.Fprintf(u.w, "%s  %s\n", u.green("◆"), u.bold(label))
}

func (u ui) failure(label string) {
	fmt.Fprintf(u.w, "%s\n%s  %s\n", u.muted("│"), u.paint("31", "■"), label)
}

func (u ui) outro(label string) {
	fmt.Fprintf(u.w, "%s\n%s  %s\n", u.muted("│"), u.accent("└"), label)
}

func (u ui) accent(s string) string  { return u.paint("36", s) }
func (u ui) green(s string) string   { return u.paint("32", s) }
func (u ui) muted(s string) string   { return u.paint("90", s) }
func (u ui) bold(s string) string    { return u.paint("1", s) }
func (u ui) command(s string) string { return u.paint("36;1", "`"+s+"`") }

func (u ui) paint(code, s string) string {
	if !u.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func supportsColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func displayPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == home {
		return "~"
	}
	prefix := home + string(filepath.Separator)
	if strings.HasPrefix(path, prefix) {
		return "~" + string(filepath.Separator) + strings.TrimPrefix(path, prefix)
	}
	return path
}

func (a *App) usage(w io.Writer) {
	fmt.Fprintln(w, `ptinstall installs and runs Plumtree components.

Usage:
  ptinstall                         open the interactive setup
  ptinstall pt install [options]    install or update pt
  ptinstall server run [options]    download and run the server in foreground
  ptinstall server install [options]
                                    install the server binary
  ptinstall doctor [options]        inspect platform, PATH, and release access
  ptinstall version                 print the installer version

Common options:
  --version VERSION                 release tag or latest
  --bin-dir DIR                     installation directory

Environment:
  GITHUB_TOKEN                      optional GitHub API token
  PTINSTALL_REPOSITORY              release repository (default Ceinl/plumtree)
  PTINSTALL_GITHUB_API              GitHub API base URL (primarily for testing)`)
}

func resolveBinDir(value string) (string, error) {
	if strings.TrimSpace(value) != "" {
		return filepath.Abs(value)
	}
	return release.DefaultBinDir()
}

func pathContains(dir string) bool {
	dir = filepath.Clean(dir)
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(entry) == dir {
			return true
		}
	}
	return false
}

func runCommand(ctx context.Context, path string, args []string, in io.Reader, out, errOut io.Writer) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = errOut
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run %s: %w", filepath.Base(path), err)
	}
	return nil
}
