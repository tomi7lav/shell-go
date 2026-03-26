package main

import (
	"fmt"
	"bufio"
	"os"
	"strings"
)


func main() {
	
	fmt.Print("$ ")

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Text()

		command := strings.Split(line, " ")[0]
		args := strings.Join(strings.Split(line, " ")[1:], " ")

		if command == "exit" {
			break
		}

		if command == "echo" {
			fmt.Println(args)
			fmt.Print("$ ")
			continue
		}

		fmt.Printf("%s: command not found", line)
		fmt.Print("\n$ ")
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
