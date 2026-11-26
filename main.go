package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"ernest/cmd"
	"github.com/chzyer/readline"
)

// startsREPL decides whether the interactive loop runs. A call with arguments is
// a one-shot command: it must exit with its own status and print nothing else,
// otherwise every JSON answer carries the farewell line and no agent can parse
// it. The loop is for a bare `ernest` on a terminal.
func startsREPL(args []string) bool {
	return len(args) <= 1
}

func main() {
	if !startsREPL(os.Args) {
		cmd.Execute()
		return
	}

	cmd.Execute()
	repl()
}

func repl() {
	rl, err := readline.New("> ")
	if err != nil {
		log.Fatalf("repl init: %v", err)
	}
	defer rl.Close()

	for {
		input, err := rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt {
				continue
			}
			fmt.Println("Tschüss!")
			os.Exit(0)
		}

		args := strings.Fields(input)
		if len(args) == 0 {
			continue
		}

		cmd.RootCmd.SetArgs(args)
		cmd.RootCmd.Execute()
	}
}
