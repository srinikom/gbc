// gocompat
package main

// os.Setenv with an empty value and os.Getenv/LookupEnv/Unsetenv/Stat
// of an empty name, the empty strings made at run time (fix found at
// M99 T9): the runtime's C string copy called memchr on an empty
// string's null pointer, which UBSan reports (GBC_SANITIZE=1).

import (
	"fmt"
	"os"
)

func main() {
	empty := string([]byte(nil)) // no storage behind it
	if err := os.Setenv("GBC_EMPTY_VALUE", empty); err != nil {
		fmt.Println(err)
	}
	v, ok := os.LookupEnv("GBC_EMPTY_VALUE")
	fmt.Printf("%q %v\n", v, ok)
	fmt.Printf("%q\n", os.Getenv(empty))
	fmt.Println(os.Setenv(empty, "x"))
	fmt.Println(os.Unsetenv("GBC_EMPTY_VALUE"))
	_, ok = os.LookupEnv("GBC_EMPTY_VALUE")
	fmt.Println(ok)
	_, err := os.Stat(empty)
	fmt.Println(err)
}
