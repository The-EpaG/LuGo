package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

type asker struct {
	In         io.Reader
	Out        io.Writer
	RequireTTY bool
	reader     *bufio.Reader
}

func newAsker() *asker {
	return &asker{In: os.Stdin, Out: os.Stdout, RequireTTY: true}
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

func (a *asker) ensureInteractive() error {
	if a.RequireTTY && !isTerminal(a.In) {
		return fmt.Errorf("confirmation required: run interactively or pass --yes")
	}
	return nil
}

func (a *asker) readLine() (string, error) {
	if a.reader == nil {
		a.reader = bufio.NewReader(a.In)
	}
	line, err := a.reader.ReadString('\n')
	if err != nil && len(strings.TrimSpace(line)) == 0 {
		return "", nil
	}
	return strings.TrimSpace(line), nil
}

func (a *asker) confirm(question string) (bool, error) {
	if err := a.ensureInteractive(); err != nil {
		return false, err
	}
	fmt.Fprintf(a.Out, "%s [y/N] ", question)
	answer, err := a.readLine()
	if err != nil {
		return false, err
	}
	switch strings.ToLower(answer) {
	case "y", "yes", "sì", "si":
		return true, nil
	default:
		return false, nil
	}
}

// commandChoice asks how to handle a runtime command request.
// It returns "yes", "no" or "always".
func (a *asker) commandChoice(question string) (string, error) {
	if err := a.ensureInteractive(); err != nil {
		return "no", err
	}
	fmt.Fprintf(a.Out, "%s [y]es/[n]o/[a]lways ", question)
	answer, err := a.readLine()
	if err != nil {
		return "no", err
	}
	switch strings.ToLower(answer) {
	case "y", "yes", "sì", "si":
		return "yes", nil
	case "a", "always", "sempre":
		return "always", nil
	default:
		return "no", nil
	}
}
