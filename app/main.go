package main

import (
	"fmt"
	"bufio"
	"os"
)


func main() {
	
	fmt.Print("$ ")

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Text()

		if line == "exit" {
			break
		}

		fmt.Printf("%s: command not found", line)
		fmt.Print("\n$ ")
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
