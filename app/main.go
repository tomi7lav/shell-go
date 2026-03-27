package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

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
		fields := strings.Fields(line)

		if len(fields) == 0 {
			continue
		}

		command := fields[0]
		args := strings.Join(fields[1:], " ")

		switch command {
		case "exit":
			return
		case "echo":
			fmt.Println(args)
		case "type":
			if len(fields) < 2 {
				fmt.Println("type: missing argument")
				continue
			}

			target := fields[1]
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
			if len(fields) < 2 {
				fmt.Println("cd: missing argument")
				continue
			}
			dir := fields[1]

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
