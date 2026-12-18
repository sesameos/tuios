package main

import (
	"fmt"

	"github.com/Gaurav-Gosain/tuios/internal/shellinteg"
	"github.com/spf13/cobra"
)

func newShellIntegrationCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "shell-integration",
		Short: "Manage the scripts that turn on prompt marks in new bash and zsh panes",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "write DIR",
		Short: "Write this build's shell integration scripts into DIR",
		Long: `Write this build's shell integration scripts into DIR, an absolute path, in
the layout tuios reads. Name the folder as [shell] integration_dir and tuios
reads the scripts from there and writes none under the state folder. A Nix
package runs this at build time and names the store path; the folder must hold
the scripts of the tuios that reads it.`,
		Example: `  tuios shell-integration write "$out/share/tuios/shell-integration"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := shellinteg.Write(args[0]); err != nil {
				return err
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), args[0])
			return err
		},
	})
	return cmd
}
