package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpdateIsDisabledInFork(t *testing.T) {
	for _, args := range [][]string{{"update"}, {"update", "--dry-run"}, {"upgrade", "-y"}} {
		cmd := NewUpdate()
		cmd.SetArgs(args[1:])
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true

		err := cmd.Execute()
		require.Error(t, err, args)
		require.Contains(t, err.Error(), "disabled", args)
	}
}
