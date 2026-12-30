package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"snapsave-backend/services"
)

const settingsFile = ".env" // in the backend folder, ignored by git

// loadSettings reads KEY=VALUE lines. Real environment variables win.
func loadSettings(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(key, "#") || os.Getenv(key) != "" {
			continue
		}
		os.Setenv(strings.TrimSpace(key), strings.Trim(strings.TrimSpace(value), `"'`))
	}
}

// connectAccount asks for an account's sessionid, checks whose it is, and
// saves it on this computer only.
func connectAccount(in io.Reader, out io.Writer) error {
	fmt.Fprint(out, `Connect an Instagram account to SnapSave

Use an account made only for this website. Instagram may block it.

1. Open a private browser window in Chrome and sign in to that account on instagram.com
2. Press Cmd+Option+I (Windows: F12), then open Application > Cookies > https://www.instagram.com
3. Copy the value next to "sessionid"

Paste it here and press Enter (it stays hidden): `)

	reader := bufio.NewReader(in)
	hideTyping(true)
	line, err := reader.ReadString('\n')
	hideTyping(false)
	fmt.Fprintln(out)
	if err != nil && line == "" {
		return errors.New("nothing was pasted")
	}
	session := cleanSession(line)
	accountID, _, _ := strings.Cut(strings.ReplaceAll(session, "%3A", ":"), ":")

	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	values := map[string]string{
		"INSTAGRAM_SESSION_ID": session,
		"INSTAGRAM_CSRF_TOKEN": hex.EncodeToString(token),
		"INSTAGRAM_DS_USER_ID": accountID,
	}
	for key, value := range values {
		os.Setenv(key, value)
	}
	if !strings.Contains(session, "%3A") && !strings.Contains(session, ":") {
		return errors.New("this does not look like an Instagram sessionid")
	}
	username, err := services.NewParserService().AccountUsername()
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "\nThis is @%s. Use this account for the website? Type yes: ", username)
	answer, _ := reader.ReadString('\n')
	if strings.ToLower(strings.TrimSpace(answer)) != "yes" {
		return errors.New("nothing was saved")
	}
	if err := saveSettings(settingsFile, values); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nConnected @%s. Restart the backend to use it.\n", username)
	return nil
}

func cleanSession(pasted string) string {
	return strings.Trim(strings.TrimPrefix(strings.TrimSpace(pasted), "sessionid="), `"'; `)
}

// saveSettings replaces the given keys and keeps every other line.
func saveSettings(path string, values map[string]string) error {
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(string(old), "\n"), "\n") {
		key, _, _ := strings.Cut(line, "=")
		if _, replaced := values[strings.TrimSpace(key)]; !replaced && line != "" {
			lines = append(lines, line)
		}
	}
	for _, key := range []string{"INSTAGRAM_SESSION_ID", "INSTAGRAM_CSRF_TOKEN", "INSTAGRAM_DS_USER_ID"} {
		lines = append(lines, key+"="+values[key])
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func hideTyping(hide bool) {
	mode := "echo"
	if hide {
		mode = "-echo"
	}
	cmd := exec.Command("stty", mode)
	cmd.Stdin = os.Stdin
	_ = cmd.Run() // not a terminal: nothing to hide
}
