// Package sshconfig parses and renders a deliberately restricted, non-executable
// subset of OpenSSH client configuration.
package sshconfig

import (
	"bufio"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const MaxConfigBytes = 64 << 10
const MaxHosts = 100

var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

type Entry struct {
	Alias        string   `json:"alias"`
	Hostname     string   `json:"hostname"`
	Port         int      `json:"port"`
	Username     string   `json:"username"`
	IdentityFile string   `json:"identity_file,omitempty"`
	ProxyJump    []string `json:"proxy_jump,omitempty"`
}

type settings struct {
	hostname, username, identity string
	port                         int
	proxy                        string
}

func valueOf(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("directive value is empty")
	}
	if raw[0] == '\'' || raw[0] == '"' {
		quote := raw[0]
		escaped := false
		end := -1
		for i := 1; i < len(raw); i++ {
			if escaped {
				escaped = false
				continue
			}
			if raw[i] == '\\' {
				escaped = true
				continue
			}
			if raw[i] == quote {
				end = i
				break
			}
		}
		if end < 0 {
			return "", errors.New("unterminated quoted value")
		}
		decoded, err := strconv.Unquote(raw[:end+1])
		if err != nil {
			return "", errors.New("invalid quoted value")
		}
		tail := strings.TrimSpace(raw[end+1:])
		if tail != "" && !strings.HasPrefix(tail, "#") {
			return "", errors.New("unexpected text after quoted value")
		}
		return decoded, nil
	}
	if i := strings.Index(raw, " #"); i >= 0 {
		raw = raw[:i]
	}
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return "", errors.New("directive value is empty")
	}
	return fields[0], nil
}

func apply(s *settings, key, value string) error {
	switch strings.ToLower(key) {
	case "hostname":
		s.hostname = value
	case "user":
		s.username = value
	case "port":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("invalid SSH port %q", value)
		}
		s.port = n
	case "identityfile":
		s.identity = value
	case "proxyjump":
		if strings.EqualFold(value, "none") {
			s.proxy = ""
			return nil
		}
		for _, alias := range strings.Split(value, ",") {
			if alias == "" || strings.ContainsAny(alias, " \t") {
				return errors.New("ProxyJump must contain comma-separated saved host aliases")
			}
		}
		s.proxy = value
	case "proxycommand":
		return errors.New("ProxyCommand is not supported because commands from SSH config are never executed")
	case "include":
		return errors.New("Include is not supported; paste a self-contained SSH config instead")
	}
	return nil
}

func Parse(input string) ([]Entry, error) {
	if len(input) > MaxConfigBytes {
		return nil, fmt.Errorf("SSH config exceeds %d bytes", MaxConfigBytes)
	}
	defaults := settings{port: 22}
	current := defaults
	active := false
	alias := ""
	entries := make([]Entry, 0)
	flush := func() error {
		if !active {
			return nil
		}
		if current.hostname == "" {
			current.hostname = alias
		}
		if current.username == "" {
			return fmt.Errorf("Host %q is missing User", alias)
		}
		entries = append(entries, Entry{Alias: alias, Hostname: current.hostname, Port: current.port, Username: current.username, IdentityFile: current.identity, ProxyJump: func() []string {
			if current.proxy == "" {
				return nil
			}
			return strings.Split(current.proxy, ",")
		}()})
		return nil
	}
	scanner := bufio.NewScanner(strings.NewReader(input))
	scanner.Buffer(make([]byte, 4096), MaxConfigBytes)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		key := fields[0]
		raw := strings.TrimSpace(line[len(key):])
		if strings.EqualFold(key, "Host") {
			if err := flush(); err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			if len(strings.Fields(raw)) != 1 {
				return nil, fmt.Errorf("line %d: exactly one Host alias is supported per Host directive", lineNo)
			}
			pattern, err := valueOf(raw)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			if pattern == "*" {
				active = false
				alias = ""
				current = defaults
				continue
			}
			if !aliasPattern.MatchString(pattern) {
				return nil, fmt.Errorf("line %d: Host alias must use only letters, digits, dot, underscore or hyphen", lineNo)
			}
			if len(entries) >= MaxHosts {
				return nil, fmt.Errorf("SSH config contains more than %d hosts", MaxHosts)
			}
			alias = pattern
			current = defaults
			active = true
			continue
		}
		if strings.EqualFold(key, "Match") {
			return nil, fmt.Errorf("line %d: Match blocks are not supported", lineNo)
		}
		value, err := valueOf(raw)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		if active {
			err = apply(&current, key, value)
		} else {
			err = apply(&defaults, key, value)
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if err := flush(); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		key := strings.ToLower(entry.Alias)
		if seen[key] {
			return nil, fmt.Errorf("duplicate Host alias %q", entry.Alias)
		}
		seen[key] = true
	}
	byIndex := map[string]int{}
	for i, entry := range entries {
		byIndex[strings.ToLower(entry.Alias)] = i
	}
	// Expand comma-separated ProxyJump lists into explicit saved-host parent links.
	for _, entry := range entries {
		if len(entry.ProxyJump) > 3 {
			return nil, fmt.Errorf("Host %q exceeds the maximum of three ProxyJump hops", entry.Alias)
		}
		for _, jump := range entry.ProxyJump {
			if !seen[strings.ToLower(jump)] {
				return nil, fmt.Errorf("Host %q references unknown ProxyJump alias %q", entry.Alias, jump)
			}
		}
		for i := 1; i < len(entry.ProxyJump); i++ {
			idx := byIndex[strings.ToLower(entry.ProxyJump[i])]
			expected := append([]string(nil), entry.ProxyJump[:i]...)
			if len(entries[idx].ProxyJump) == 0 {
				entries[idx].ProxyJump = expected
			} else if strings.Join(entries[idx].ProxyJump, ",") != strings.Join(expected, ",") {
				return nil, fmt.Errorf("Host %q has conflicting ProxyJump chain configuration", entry.ProxyJump[i])
			}
		}
	}
	byAlias := map[string]Entry{}
	for _, entry := range entries {
		byAlias[strings.ToLower(entry.Alias)] = entry
	}
	for _, entry := range entries {
		visited := map[string]bool{strings.ToLower(entry.Alias): true}
		current := entry
		for len(current.ProxyJump) > 0 {
			direct := strings.ToLower(current.ProxyJump[len(current.ProxyJump)-1])
			if visited[direct] {
				return nil, fmt.Errorf("Host %q has a cyclic ProxyJump chain", entry.Alias)
			}
			visited[direct] = true
			current = byAlias[direct]
		}
	}
	return entries, nil
}

func Render(entries []Entry) (string, error) {
	if len(entries) > MaxHosts {
		return "", fmt.Errorf("cannot export more than %d hosts", MaxHosts)
	}
	var b strings.Builder
	seen := map[string]bool{}
	for _, e := range entries {
		if !aliasPattern.MatchString(e.Alias) || strings.TrimSpace(e.Hostname) == "" || strings.TrimSpace(e.Username) == "" || e.Port < 1 || e.Port > 65535 {
			return "", errors.New("host entry is incomplete")
		}
		key := strings.ToLower(e.Alias)
		if seen[key] {
			return "", fmt.Errorf("duplicate Host alias %q", e.Alias)
		}
		seen[key] = true
	}
	for _, e := range entries {
		if len(e.ProxyJump) > 3 {
			return "", errors.New("ProxyJump chain exceeds three hops")
		}
		for _, jump := range e.ProxyJump {
			if !seen[strings.ToLower(jump)] {
				return "", fmt.Errorf("unknown ProxyJump alias %q", jump)
			}
		}
	}
	for _, e := range entries {
		fmt.Fprintf(&b, "Host %s\n  HostName %s\n  Port %d\n  User %s\n", e.Alias, strconv.Quote(e.Hostname), e.Port, strconv.Quote(e.Username))
		if e.IdentityFile != "" {
			fmt.Fprintf(&b, "  IdentityFile %s\n", strconv.Quote(e.IdentityFile))
		}
		if len(e.ProxyJump) > 0 {
			fmt.Fprintf(&b, "  ProxyJump %s\n", strings.Join(e.ProxyJump, ","))
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
