package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/journeycodesayush/devlog/internal/entry"
	"github.com/journeycodesayush/devlog/internal/store"
)

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `devlog - a terminal-based devlog tool

Usage:
  devlog <command> [arguments]

Commands:
  add [-t tag] -m "message"   Add a new entry
  list [-n count]             List entries (latest first; all if -n omitted)
  search "keyword"            Search entries by keyword
  delete <id>                 Delete an entry by id

Run 'devlog help' to see this message.`)
}

func openStore() (*store.SQLiteStore, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("finding home directory: %w", err)
	}

	dbDir := filepath.Join(homeDir, ".devlog")
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return nil, fmt.Errorf("creating %s: %w", dbDir, err)
	}

	return store.New(filepath.Join(dbDir, "devlog.db"))
}

func printEntries(w io.Writer, list []entry.Entry) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tTIME\tTAG\tPROJECT\tMESSAGE")
	for _, ent := range list {
		fmt.Fprintln(tw, strings.Join(ent.Fields(), "\t"))
	}
	tw.Flush()
}

// parse runs fs.Parse and reports whether the command should continue.
// If not, code is the exit code to return (0 for -h, 2 for a bad flag).
func parse(fs *flag.FlagSet, args []string) (code int, ok bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	return 0, true
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// run executes one devlog invocation. args excludes the program name.
func run(args []string, stdout, stderr io.Writer, open func() (*store.SQLiteStore, error)) int {
	if len(args) < 1 {
		printHelp(stdout)
		return 1
	}

	cmd, rest := args[0], args[1:]

	switch cmd {
	case "add", "list", "search", "delete":
	case "help":
		printHelp(stdout)
		return 0
	default:
		printHelp(stdout)
		return 1
	}

	st, err := open()
	if err != nil {
		fmt.Fprintf(stdout, "Error: %v\n", err)
		return 1
	}
	defer st.Close()

	switch cmd {
	case "add":
		fs := newFlagSet("add", stderr)
		tag := fs.String("t", "", "tag for the entry")
		message := fs.String("m", "", "message")

		if code, ok := parse(fs, rest); !ok {
			return code
		}

		if fs.NArg() != 0 || *message == "" {
			fmt.Fprintln(stdout, `Usage: devlog add [-t tag] -m "message"`)
			return 1
		}

		if err := st.Add(*message, *tag); err != nil {
			fmt.Fprintln(stderr, "Error adding entry:", err)
			return 1
		}

		fmt.Fprintln(stdout, "Entry added successfully")

	case "list":
		fs := newFlagSet("list", stderr)
		n := fs.Int("n", 0, "show only the latest n entries (0 = all)")
		if code, ok := parse(fs, rest); !ok {
			return code
		}
		if fs.NArg() > 0 || *n < 0 {
			fmt.Fprintln(stdout, "Usage: devlog list [-n count]")
			return 1
		}
		list, err := st.List(*n)
		if err != nil {
			fmt.Fprintln(stdout, "Error listing entries:", err)
			return 1
		}
		if len(list) == 0 {
			fmt.Fprintln(stdout, "No entries.")
			return 0
		}
		printEntries(stdout, list)

	case "search":
		fs := newFlagSet("search", stderr)
		if code, ok := parse(fs, rest); !ok {
			return code
		}
		if fs.NArg() != 1 {
			fmt.Fprintln(stdout, "Usage: devlog search \"keyword\"")
			return 1
		}
		matches, err := st.Search(fs.Arg(0))
		if err != nil {
			fmt.Fprintln(stdout, "Error searching entries:", err)
			return 1
		}
		if len(matches) == 0 {
			fmt.Fprintln(stdout, "No matches.")
			return 0
		}
		printEntries(stdout, matches)

	case "delete":
		fs := newFlagSet("delete", stderr)
		if code, ok := parse(fs, rest); !ok {
			return code
		}
		if fs.NArg() < 1 {
			fmt.Fprintln(stdout, "Usage: devlog delete <id>")
			return 1
		}
		id, err := strconv.Atoi(fs.Arg(0))
		if err != nil {
			fmt.Fprintln(stdout, "Invalid id:", fs.Arg(0))
			return 1
		}
		if err := st.Delete(id); err != nil {
			fmt.Fprintln(stdout, "Error deleting message with id:", id)
			return 1
		}
	}

	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, openStore))
}
