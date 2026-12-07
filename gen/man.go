package gen

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// RenderManpage renders the command-reference markdown for root: the intro
// block, one section per visible command and subcommand, then the footer
// block. It walks the live tree, so it reads cmd.Long/cmd.Example and the flag
// set off each command and stays in sync with the CLI's help text.
//
// root should be the assembled top-level command — including the generator
// command that renders the page — so by the time this runs the tree is
// complete. Hidden commands and Cobra's built-in helpers are skipped, and a
// hidden command's subcommands are skipped with it: a hidden group has no
// reference section, so neither do its children.
//
// intro is required; footer is optional (nil appends nothing). Both are
// markdown and are written verbatim, so a caller owns the page's pandoc front
// matter, headings, and cross-references.
func RenderManpage(root *cobra.Command, intro, footer Text) (string, error) {
	if root == nil {
		return "", errors.New("gen: render manpage for nil root")
	}

	if intro == nil {
		return "", errors.New("gen: manpage has no intro")
	}

	preamble, err := intro()
	if err != nil {
		return "", fmt.Errorf("read manpage intro: %w", err)
	}

	var b strings.Builder

	b.Write(preamble)
	ensureBlankLine(&b)

	b.WriteString("# COMMANDS\n\n")

	for _, c := range root.Commands() {
		if skipInManpage(c) {
			continue
		}

		writeCommandSection(&b, c)

		for _, sub := range c.Commands() {
			if skipInManpage(sub) {
				continue
			}

			writeCommandSection(&b, sub)
		}
	}

	if err := writeFooter(&b, footer); err != nil {
		return "", err
	}

	return b.String(), nil
}

// ensureBlankLine terminates b with a blank line (two newlines) unless it is
// already empty or already ends that way, so hand-authored blocks and
// generated sections join without running together.
func ensureBlankLine(b *strings.Builder) {
	s := b.String()

	switch {
	case s == "":
	case strings.HasSuffix(s, "\n\n"):
	case strings.HasSuffix(s, "\n"):
		b.WriteByte('\n')
	default:
		b.WriteString("\n\n")
	}
}

// writeFooter appends the optional closing markdown block.
func writeFooter(b *strings.Builder, footer Text) error {
	if footer == nil {
		return nil
	}

	text, err := footer()
	if err != nil {
		return fmt.Errorf("read manpage footer: %w", err)
	}

	ensureBlankLine(b)
	b.Write(text)

	return nil
}

// skipInManpage reports whether a command should be omitted from the
// generated reference (hidden internals and Cobra's built-in helpers).
func skipInManpage(c *cobra.Command) bool {
	switch c.Name() {
	case "help", "completion":
		return true
	}

	return c.Hidden
}

// writeCommandSection appends one command's reference section: its long
// description, usage line, options (as a pandoc definition list), and
// examples.
func writeCommandSection(b *strings.Builder, c *cobra.Command) {
	fmt.Fprintf(b, "## %s\n\n", c.CommandPath())

	if long := strings.TrimSpace(c.Long); long != "" {
		b.WriteString(long)
		b.WriteString("\n\n")
	} else if c.Short != "" {
		b.WriteString(c.Short)
		b.WriteString("\n\n")
	}

	fmt.Fprintf(b, "Usage:\n\n```\n%s\n```\n\n", c.UseLine())

	var flags strings.Builder

	c.Flags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}

		writeFlagDef(&flags, f)
	})

	if flags.Len() > 0 {
		b.WriteString("Options:\n\n")
		b.WriteString(flags.String())
	}

	if ex := strings.TrimSpace(c.Example); ex != "" {
		fmt.Fprintf(b, "Examples:\n\n```sh\n%s\n```\n\n", ex)
	}
}

// writeFlagDef renders one flag as a pandoc definition-list entry, which
// the man writer turns into a tagged paragraph (.TP).
func writeFlagDef(b *strings.Builder, f *pflag.Flag) {
	term := "`--" + f.Name + "`"
	if f.Shorthand != "" {
		term += ", `-" + f.Shorthand + "`"
	}

	if arg := f.Value.Type(); arg != "bool" {
		term += " *" + arg + "*"
	}

	usage := f.Usage
	if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "0" {
		usage += fmt.Sprintf(` (default "%s")`, f.DefValue)
	}

	fmt.Fprintf(b, "%s\n:   %s\n\n", term, usage)
}
