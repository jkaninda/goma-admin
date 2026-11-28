package services

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// A minimal Redis (RESP2) client covering what analytics needs: AUTH, SELECT
// and XREVRANGE. It avoids a client library for three read-only commands.

type streamEntry struct {
	ID     string
	Fields map[string]string
}

type redisConn struct {
	conn net.Conn
	r    *bufio.Reader
}

// dialRedis connects to a redis:// or rediss:// URL:
// redis://[user:password@]host:port[/db].
func dialRedis(ctx context.Context, rawURL string) (*redisConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Redis URL: %w", err)
	}
	if u.Scheme != "redis" && u.Scheme != "rediss" {
		return nil, fmt.Errorf("redis URL must start with redis:// or rediss://")
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "6379")
	}

	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var conn net.Conn
	if u.Scheme == "rediss" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", host)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", host)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to Redis at %s: %w", host, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	rc := &redisConn{conn: conn, r: bufio.NewReader(conn)}

	if u.User != nil {
		password, hasPassword := u.User.Password()
		args := []string{"AUTH", password}
		if !hasPassword {
			args = []string{"AUTH", u.User.Username()}
		} else if u.User.Username() != "" {
			args = []string{"AUTH", u.User.Username(), password}
		}
		if _, err := rc.do(args...); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("redis AUTH failed: %w", err)
		}
	}
	if db := strings.Trim(u.Path, "/"); db != "" && db != "0" {
		if _, err := strconv.Atoi(db); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("invalid Redis database %q", db)
		}
		if _, err := rc.do("SELECT", db); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("redis SELECT failed: %w", err)
		}
	}
	return rc, nil
}

func (c *redisConn) Close() error { return c.conn.Close() }

func (c *redisConn) do(args ...string) (any, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := io.WriteString(c.conn, b.String()); err != nil {
		return nil, err
	}
	return c.read()
}

type redisError string

func (e redisError) Error() string { return string(e) }

func (c *redisConn) read() (any, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if line == "" {
		return nil, errors.New("redis: empty reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, redisError(line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		out := make([]any, n)
		for i := range out {
			if out[i], err = c.read(); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("redis: unexpected reply %q", line)
}

// xrevrange reads up to count entries from the newest down to (and
// excluding, when exclusive) the given end ID.
func (c *redisConn) xrevrange(stream, end string, count int) ([]streamEntry, error) {
	reply, err := c.do("XREVRANGE", stream, end, "-", "COUNT", strconv.Itoa(count))
	if err != nil {
		return nil, err
	}
	items, _ := reply.([]any)
	entries := make([]streamEntry, 0, len(items))
	for _, item := range items {
		pair, ok := item.([]any)
		if !ok || len(pair) != 2 {
			continue
		}
		id, _ := pair[0].(string)
		kv, _ := pair[1].([]any)
		fields := make(map[string]string, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			k, _ := kv[i].(string)
			v, _ := kv[i+1].(string)
			fields[k] = v
		}
		entries = append(entries, streamEntry{ID: id, Fields: fields})
	}
	return entries, nil
}

// prevStreamID returns the ID just before id, for paging XREVRANGE without
// re-reading the last entry ("1700000000000-0" -> "1699999999999-18446744073709551615").
func prevStreamID(id string) string {
	ms, seq, ok := strings.Cut(id, "-")
	if !ok {
		return id
	}
	s, err := strconv.ParseUint(seq, 10, 64)
	if err != nil {
		return id
	}
	if s > 0 {
		return fmt.Sprintf("%s-%d", ms, s-1)
	}
	m, err := strconv.ParseUint(ms, 10, 64)
	if err != nil || m == 0 {
		return "0-0"
	}
	return fmt.Sprintf("%d-%d", m-1, uint64(18446744073709551615))
}
