// Command shiji launches the desktop task list or forwards a request to it.
package main

import (
	"fmt"
	"log"
	"os"
	"runtime"

	"shiji/internal/app"
)

// The Makefile embeds the release version at link time.
var version = "dev"

func main() {
	runtime.LockOSThread()
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	action := "show"
	if len(args) > 0 {
		switch args[0] {
		case "--background", "--add", "--widget":
			action = args[0][2:]
		case "--version":
			fmt.Println("时记", version)
			return nil
		case "--help":
			fmt.Println("shiji [--add | --widget | --background | --version | --help]")
			return nil
		default:
			return fmt.Errorf("未知参数 %s", args[0])
		}
	}
	return app.Run(action, version)
}
