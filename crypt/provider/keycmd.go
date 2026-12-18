package provider

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/crypt"
	"github.com/jordanbrauer/hex/errors"
)

const (
	keyWriteFlagUsage = "write the key to an env-format file at PATH (refuses to overwrite without --force)"
	keyForceFlagUsage = "overwrite an existing --write target"
)

// KeyCommand returns the generated-app `key` command group with the `generate`
// subcommand mounted. Consumer apps mount it on their root command:
//
//	root.AddCommand(cryptprovider.KeyCommand())
//
// which yields `myapp key generate`. The command is app-owned and is not part
// of the global hex scaffolder CLI.
func KeyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "key",
		Short: "Manage the application encryption key",
		Long: "Manage the application encryption key used by hex/crypt.\n" +
			"Keys are versioned and may be rotated by setting HEX_APP_KEY and\n" +
			"listing retired keys in HEX_APP_KEY_PREVIOUS.",
	}

	cmd.AddCommand(KeyGenerateCommand())

	return cmd
}

// KeyGenerateCommand returns the `key generate` command. It generates a random
// 32-byte AES-256 key in base64url form ("v1:<base64url>") and prints it to
// stdout, or writes it atomically with mode 0600 to the --write path as
// `HEX_APP_KEY=<key>`. It never sends the key to logs, and an existing --write
// target is left untouched unless --force is passed (no silent overwrite and
// no automatic backups).
func KeyGenerateCommand() *cobra.Command {
	var (
		writePath string
		force     bool
	)

	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate a new application encryption key",
		Long: "Generates a fresh 32-byte AES-256 application key in base64url form.\n" +
			"Without --write the key is printed once to stdout for you to place in\n" +
			"your environment or secret store. With --write PATH the key is written\n" +
			"atomically to an env-format file as HEX_APP_KEY=<key> with mode 0600.\n" +
			"An existing path is never overwritten silently; pass --force to replace\n" +
			"it. No backup file is created.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				// Do not echo rejected arguments: callers may have pasted a
				// secret on the command line by mistake.
				return errors.Invalid("key.unexpected_argument", "key generate accepts no positional arguments")
			}

			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if force && writePath == "" {
				return errors.Invalid("key.invalid_flags", "--force requires --write")
			}

			key, err := crypt.GenerateKey(crypt.DefaultKeyID)
			if err != nil {
				return fmt.Errorf("key generate: %w", err)
			}

			out := cmd.OutOrStdout()
			if writePath == "" {
				_, err := fmt.Fprintln(out, key)

				return err
			}

			if err := writeKeyFile(writePath, key, force); err != nil {
				return err
			}

			_, err = fmt.Fprintf(out, "wrote %s to %s\n", EnvAppKey, writePath)

			return err
		},
	}

	cmd.Flags().StringVar(&writePath, "write", "", keyWriteFlagUsage)
	cmd.Flags().BoolVar(&force, "force", false, keyForceFlagUsage)

	return cmd
}

// writeKeyFile atomically writes an env-format line containing the generated
// key. Without force it refuses to replace an existing file and uses a hard
// link from the temp file so the no-overwrite guarantee is race-safe.
func writeKeyFile(path, key string, force bool) error {
	contents := []byte(EnvAppKey + "=" + key + "\n")

	if !force {
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("key generate: %s already exists (use --force to overwrite)", path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("key generate: inspect %s: %w", path, err)
		}
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".key-generate-*")
	if err != nil {
		return fmt.Errorf("key generate: create temporary file: %w", err)
	}

	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if err := writeTempFile(tmp, contents); err != nil {
		_ = tmp.Close()

		return fmt.Errorf("key generate: write temporary file: %w", err)
	}

	if force {
		if err := os.Rename(tmpName, path); err != nil {
			return fmt.Errorf("key generate: replace %s: %w", path, err)
		}

		return nil
	}

	if err := os.Link(tmpName, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("key generate: %s already exists (use --force to overwrite)", path)
		}

		return fmt.Errorf("key generate: create %s: %w", path, err)
	}

	return nil
}

func writeTempFile(tmp *os.File, contents []byte) error {
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}

	if _, err := tmp.Write(contents); err != nil {
		return err
	}

	if err := tmp.Sync(); err != nil {
		return err
	}

	return tmp.Close()
}
