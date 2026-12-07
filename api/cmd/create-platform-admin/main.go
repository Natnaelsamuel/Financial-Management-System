package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

func main() {
	address := flag.String("email", "", "Email of the account to create or promote")
	name := flag.String("name", "", "Name for a new account")
	passwordStdin := flag.Bool("password-stdin", false, "Read a new account password as one line from standard input")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *address, *name, *passwordStdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, address, name string, passwordStdin bool) error {
	if address == "" || flag.NArg() != 0 {
		return errors.New("use -email to identify the account and -name -password-stdin for a new account")
	}
	databaseURL := os.Getenv("PLATFORM_ADMIN_DATABASE_URL")
	if databaseURL == "" {
		return errors.New("set PLATFORM_ADMIN_DATABASE_URL to a fin_owner database URL")
	}
	var password string
	if passwordStdin {
		// A UTF-8 password of at most 128 characters uses at most 512 bytes.
		line, err := bufio.NewReader(io.LimitReader(os.Stdin, 515)).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return errors.New("could not read the password from standard input")
		}
		password = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if len(password) > 512 {
			return auth.ErrProvisionNewUser
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	owner, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return errors.New("could not connect using PLATFORM_ADMIN_DATABASE_URL")
	}
	defer func() { _ = owner.Close(context.Background()) }()
	result, err := auth.ProvisionPlatformAdmin(ctx, owner, address, name, password)
	if err != nil {
		var issue auth.ProvisionError
		if errors.As(err, &issue) {
			return issue
		}
		return errors.New("could not provision the platform admin, check that database migrations are current")
	}
	fmt.Printf("Account %s (user ID %s)\n", result.Action, result.User.ID)
	return nil
}
