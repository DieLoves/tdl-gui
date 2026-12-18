package cmd

import (
	"github.com/go-faster/errors"
	"github.com/spf13/cobra"

	"github.com/iyear/tdl/app/update"
)

// errUpdateDisabled: app/update installs upstream iyear/tdl releases, which
// would silently replace this fork and drop its fixes. Re-enable once the fork
// publishes its own releases.
var errUpdateDisabled = errors.New("self-update is disabled in this fork: it would install upstream iyear/tdl over this build; rebuild from source instead")

func NewUpdate() *cobra.Command {
	var opts update.Options

	cmd := &cobra.Command{
		Use:     "update",
		Aliases: []string{"upgrade"},
		Short:   "Update tdl to the latest version (disabled in this fork)",
		GroupID: groupTools.ID,
		Long: `Self-update is disabled in this fork: it would download upstream
iyear/tdl releases and replace this build. Rebuild from source instead.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return errUpdateDisabled
		},
	}

	cmd.Flags().BoolVarP(&opts.Yes, "yes", "y", false, "update without confirmation prompt")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "report whether an update is available without downloading")
	cmd.Flags().StringVarP(&opts.Target, "version", "v", "", "install a specific release tag instead of the latest (e.g. v0.20.4)")
	cmd.Flags().BoolVarP(&opts.Force, "force", "f", false, "reinstall even when up to date; also allows downgrades")

	return cmd
}
