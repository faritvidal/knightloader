package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hostname"
)

// allowHost lets the interface open under one more host name, for an install
// people reach through a proxy alone and so under no name that works by
// itself. It asks the running server at addr, which keeps the list.
func allowHost(addr, base string, args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("name exactly one host: knightloader allow-host files.example.com")
	}
	name, err := hostname.Clean(args[0])
	if err != nil {
		return err
	}
	if hostname.AtHome(name) {
		_, err := fmt.Fprintf(out, "%s works without being allowed\n", name)
		return err
	}
	ip, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("KL_ADDR: %w", err)
	}
	if parsed := net.ParseIP(ip); parsed != nil && parsed.IsUnspecified() {
		ip = ""
	}
	body, err := json.Marshal(map[string]string{"host": name})
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 15 * time.Second}
	resp, err := client.Post("http://"+net.JoinHostPort(cmp.Or(ip, "127.0.0.1"), port)+base+"/api/hosts", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("KnightLoader has to be running for this: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		_, err = fmt.Fprintf(out, "KnightLoader opens under %s\n", name)
		return err
	case http.StatusUnauthorized:
		_, err = fmt.Fprintf(out, "KnightLoader asks for a sign-in, so it opens under %s and every other name already\n", name)
		return err
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
	return fmt.Errorf("KnightLoader answered %s: %s", resp.Status, bytes.TrimSpace(answer))
}
