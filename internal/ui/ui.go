package ui

import (
	"fmt"
	"os"
)

func Info(message string) {
	fmt.Println(message)
}

func Infof(format string, args ...interface{}) {
	fmt.Printf(format, args...)
}

func Error(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
}

func Errorf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
}
