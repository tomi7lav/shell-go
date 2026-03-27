package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func parseCommandAndArgs(line string) (string, string) {
	split := strings.Split(line, " ")
	command, args := split[0], strings.Join(split[1:], " ")
	processedArgs := []rune{}
	inQuote := false
	var prevChar rune

	for _, char := range args {
	
		if char == '\'' && !inQuote {
			inQuote = true
			continue
		} else if char == '\'' && inQuote {
			inQuote = false
			continue
		}
		// fmt.Println(!inQuote, char == ' ', prevChar == ' ', "char: ", char, "prevChar: ", prevChar)
		if inQuote && char == ' ' {
			processedArgs = append(processedArgs, char)
			prevChar = char
		} else if !inQuote && char == ' ' && prevChar != ' ' {
			// fmt.Println("adding space")
			processedArgs = append(processedArgs, char)
			prevChar = char
			continue
		} else if !inQuote && char == ' ' && prevChar == ' ' {
			// fmt.Println("skipping space")
			continue
		} else {
			processedArgs = append(processedArgs, char)
			prevChar = char
		}
	}

	return command, string(processedArgs)

}

func main() {
	builtins := map[string]bool{
		"echo": true,
		"type": true,
		"exit": true,
		"pwd": true,
		"cd": true,
	}

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("$ ")
		if !scanner.Scan() {
			break
		}

		line := scanner.Text()
		command, args := parseCommandAndArgs(line)

		switch command {
		case "exit":
			return
		case "echo":
			
			fmt.Println(strings.Trim(args, "'"))
		case "type":
			if args == "" {
				fmt.Println("type: missing operand")
				continue
			}
			target := args
			if builtins[target] {
				fmt.Printf("%s is a shell builtin\n", target)
			} else {
				fullPath, err := exec.LookPath(target)
				if err != nil {
					fmt.Printf("%s: not found\n", target)
				} else {
					fmt.Printf("%s is %s\n", target, fullPath)
				}
			}
		case "cd":
			if args == "" {
				fmt.Println("cd: missing operand")
				continue
			}
			dir := args

			if dir == "~" {
				dir = os.Getenv("HOME")
			}

			_, err := os.Stat(dir)
			if err != nil {
				fmt.Printf("cd: %s: No such file or directory\n", dir)
				continue
			}
			err = os.Chdir(dir)
			if err != nil {
				fmt.Println("cd: error changing directory")
				continue
			}
		case "pwd":
			dir, err := os.Getwd()
			if err != nil {
				fmt.Println("pwd: error getting current directory")
				continue
			}
			fmt.Println(dir)
		default:
			_, err := exec.LookPath(command)
			if err != nil {
				fmt.Printf("%s: command not found\n", command)
				continue
			}
			
			output, err := exec.Command(command, strings.Split(args, " ")...).Output()
			if err != nil {
				fmt.Printf("%s: command not executed\n", err)
				continue
			}
			fmt.Println(strings.TrimSpace(string(output)))
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
