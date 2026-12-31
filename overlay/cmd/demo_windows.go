// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
//go:build windows

package cmd

import "github.com/spf13/cobra"

// Called once by the build overlay at the beginning of upstream cmd.Execute.
// All upstream init functions have completed by now. Construct a small root
// so inherited service commands and persistent configuration flags stay out.
func installWindowsDemo() {
	cobra.MousetrapHelpText = ""
	rootCmd.ResetCommands()
	rootCmd = &cobra.Command{
		Use:               "noca-api-demo",
		Short:             "NOCA Windows API packaging example",
		Long:              "Offline API envelope demo built from the upstream NOCA Go CLI.\nCommunity example. No network transport, model credentials, or agent runtime.",
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	rootCmd.AddCommand(versionCmd, newAPICommand())
}
