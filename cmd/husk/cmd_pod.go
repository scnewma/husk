package main

import "github.com/spf13/cobra"

func podCommand() *cobra.Command {
	return &cobra.Command{
		Use: "pod",
	}
}
