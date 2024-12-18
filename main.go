package main

import (
"cardier/cmd"
"strings"
	"github.com/chzyer/readline"
)

func main() {
    cmd.Execute()
		// enter repl loop
		rl, _ := readline.New("> ")
		defer rl.Close()
		for {
			input, _ := rl.Readline()
			args := strings.Fields(input)
			cmd.RootCmd.SetArgs(args)
			cmd.RootCmd.Execute()
		}
}
