//go:build !darwin && !linux

package main

import "fmt"

func runVPTY(args []string) int {
	fmt.Println("vpty is only implemented on darwin and linux")
	return 1
}
