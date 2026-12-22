// Command demotoken prints the GitHub access token the demo server stores for a user, for press/seed/seed.py.
// It reads the encrypted users.github_token payload on stdin and APP_KEY from the environment.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/crypt"
)

func main() {
	payload, err := io.ReadAll(os.Stdin)
	if err == nil {
		err = run(strings.TrimSpace(string(payload)))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "demotoken:", err)
		os.Exit(1)
	}
}

func run(payload string) error {
	cipher, err := crypt.ParseCipher("AES-256-CBC")
	if err != nil {
		return err
	}
	enc, err := crypt.New(os.Getenv("APP_KEY"), cipher)
	if err != nil {
		return err
	}
	plain, err := enc.DecryptString(payload)
	if err != nil {
		return err
	}
	var tok social.Token
	if err := json.Unmarshal([]byte(plain), &tok); err != nil {
		return err
	}
	fmt.Print(tok.Access)
	return nil
}
