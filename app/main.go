package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func parseTokens(line string) []string {
	tokens := []string{}
	current := []rune{}
	inSingleQuote := false
	inDoubleQuote := false
	inBackslash := false

	flush := func() {
		if len(current) > 0 {
			tokens = append(tokens, string(current))	
			current = current[:0]
		}
	}

	for _, ch := range line {
		switch {
			case inBackslash && ch == '\\':
				inBackslash = false
				current = append(current, '\\')
			case ch == '\\' && !inSingleQuote:
				inBackslash = true
			case ch == '\'' && !inDoubleQuote && !inBackslash:
				inSingleQuote = !inSingleQuote
				inBackslash = false
			case ch == '"' && !inSingleQuote && !inBackslash:
				inDoubleQuote = !inDoubleQuote
				inBackslash = false
			case ch == '"' && inDoubleQuote && inBackslash:
				inBackslash = false
				current = append(current, '"')
			case ch == '\\' && inDoubleQuote && inBackslash:
				inBackslash = false
				current = append(current, '\\')
			case ch == ' ' && !inSingleQuote && !inDoubleQuote && !inBackslash:
				inBackslash = false
				flush()
			default:
				inBackslash = false
				current = append(current, ch)
		}
	}

	flush()
	return tokens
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
		tokens := parseTokens(line)
		if len(tokens) == 0 {
			continue
		}
		command := tokens[0]
		args := tokens[1:]

		switch command {
		case "exit":
			return
		case "echo":
			fmt.Println(strings.Join(args, " "))
		case "type":
			if len(args) == 0 {
				fmt.Println("type: missing operand")
				continue
			}
			target := args[0]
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
			if len(args) == 0 {
				fmt.Println("cd: missing operand")
				continue
			}
			dir := args[0]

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

			cmd := exec.Command(command, args...)
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				continue
			}
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
