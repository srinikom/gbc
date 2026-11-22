package main

// syscall.Exec (docs/design/0036-files-processes.md decision 6) replaces
// the process with echo, found with exec.LookPath; output printed before
// the call is flushed first; a failed Exec returns the errno. The
// replaced process never returns to the leak check.

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func main() {
	fmt.Println("before exec, pid known:", syscall.Getpid() == os.Getpid())
	fmt.Println(syscall.SIGINT, syscall.SIGTERM, syscall.Signal(99))
	err := syscall.Exec(&"/nonexistent/echo", []string{"echo"}[:], os.Environ()[:])
	fmt.Println("failed exec:", err)
	binary, err := exec.LookPath(&"echo")
	if err != nil {
		panic(err)
	}
	args := []string{"echo", "from", "echo"}
	env := os.Environ()
	err = syscall.Exec(&binary, args[:], env[:])
	panic(err)
}

// Equivalent Go program (same output):
//
//	package main
//
//	import (
//		"fmt"
//		"os"
//		"os/exec"
//		"syscall"
//	)
//
//	func main() {
//		fmt.Println("before exec, pid known:", syscall.Getpid() == os.Getpid())
//		fmt.Println(syscall.SIGINT, syscall.SIGTERM, syscall.Signal(99))
//		err := syscall.Exec("/nonexistent/echo", []string{"echo"}, os.Environ())
//		fmt.Println("failed exec:", err)
//		binary, err := exec.LookPath("echo")
//		if err != nil {
//			panic(err)
//		}
//		args := []string{"echo", "from", "echo"}
//		env := os.Environ()
//		err = syscall.Exec(binary, args, env)
//		panic(err)
//	}
