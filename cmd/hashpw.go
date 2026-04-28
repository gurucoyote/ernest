package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var hashpwCmd = &cobra.Command{
	Use:   "hashpw [password]",
	Short: "Hash a password for admin authentication",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		hash, err := HashPassword(args[0])
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			return
		}
		fmt.Println(hash)
	},
}

func init() {
	RootCmd.AddCommand(hashpwCmd)
}
