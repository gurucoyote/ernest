package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"ernest/cmd"
	"github.com/chzyer/readline"
)

func main() {
	cmd.Execute()

	// enter repl loop
	rl, err := readline.New("> ")
	if err != nil {
		log.Fatalf("REPL init fehlgeschlagen: %v", err)
	}
	defer rl.Close()

	for {
		input, err := rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt {
				continue
			}
			fmt.Println("Tschuess!")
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
