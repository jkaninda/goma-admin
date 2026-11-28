package services

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeRedis serves AUTH, SELECT and XREVRANGE over RESP from an in-memory
// stream, newest last.
type fakeRedis struct {
	ln       net.Listener
	password string
	entries  []streamEntry
	authed   bool
}

func (f *fakeRedis) serve(t *testing.T) {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(t, conn)
	}
}

func readCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
	args := make([]string, n)
	for i := range args {
		if _, err := r.ReadString('\n'); err != nil { // $len
			return nil, err
		}
		v, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		args[i] = strings.TrimSuffix(v, "\r\n")
	}
	return args, nil
}

func (f *fakeRedis) handle(t *testing.T, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	for {
		args, err := readCommand(r)
		if err != nil {
			return
		}
		switch strings.ToUpper(args[0]) {
		case "AUTH":
			if args[len(args)-1] != f.password {
				_, _ = io.WriteString(conn, "-WRONGPASS invalid password\r\n")
				continue
			}
			f.authed = true
			_, _ = io.WriteString(conn, "+OK\r\n")
		case "SELECT":
			_, _ = io.WriteString(conn, "+OK\r\n")
		case "XREVRANGE":
			end := args[2]
			count, _ := strconv.Atoi(args[5])
			var out []streamEntry
			for i := len(f.entries) - 1; i >= 0 && len(out) < count; i-- {
				if end != "+" && compareIDs(f.entries[i].ID, end) > 0 {
					continue
				}
				out = append(out, f.entries[i])
			}
			var b strings.Builder
			fmt.Fprintf(&b, "*%d\r\n", len(out))
			for _, e := range out {
				v := e.Fields["e"]
				fmt.Fprintf(&b, "*2\r\n$%d\r\n%s\r\n*2\r\n$1\r\ne\r\n$%d\r\n%s\r\n", len(e.ID), e.ID, len(v), v)
			}
			_, _ = io.WriteString(conn, b.String())
		default:
			_, _ = io.WriteString(conn, "-ERR unknown command\r\n")
		}
	}
}

func compareIDs(a, b string) int {
	am, as, _ := strings.Cut(a, "-")
	bm, bs, _ := strings.Cut(b, "-")
	ami, _ := strconv.ParseUint(am, 10, 64)
	bmi, _ := strconv.ParseUint(bm, 10, 64)
	if ami != bmi {
		if ami < bmi {
			return -1
		}
		return 1
	}
	asi, _ := strconv.ParseUint(as, 10, 64)
	bsi, _ := strconv.ParseUint(bs, 10, 64)
	switch {
	case asi < bsi:
		return -1
	case asi > bsi:
		return 1
	}
	return 0
}

func TestReadAnalyticsAndAggregate(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	f := &fakeRedis{ln: ln, password: "s3cret"}

	now := time.Now()
	old := now.Add(-3 * time.Hour).UnixMilli()
	add := func(ms int64, seq int, ev analyticsEvent) {
		ev.Ts = ms
		b, _ := json.Marshal(ev)
		f.entries = append(f.entries, streamEntry{ID: fmt.Sprintf("%d-%d", ms, seq), Fields: map[string]string{"e": string(b)}})
	}
	add(old, 0, analyticsEvent{Route: "api", Status: 200, VID: "old"}) // outside the window
	// 12000 events in the last 10 minutes: pages of 5000 must be followed.
	for i := 0; i < 12000; i++ {
		ms := now.Add(-10*time.Minute).UnixMilli() + int64(i*50)
		ev := analyticsEvent{Route: "api", Method: "GET", Status: 200, Path: "/api/items", DurationMs: int64(i % 100),
			VID: fmt.Sprintf("v%d", i%300), Country: "US", Backend: "http://stable"}
		if i%10 == 0 {
			ev.Backend, ev.Status = "http://canary", 503
		}
		add(ms, i%2, ev)
	}
	add(now.UnixMilli(), 0, analyticsEvent{Route: "web", Status: 404, Path: "/nope", VID: "w", Gateway: "gw-2"})
	go f.serve(t)

	url := "redis://:s3cret@" + ln.Addr().String() + "/2"
	events, truncated, err := readAnalytics(context.Background(), url, "goma:analytics", now.Add(-time.Hour), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if truncated || len(events) != 12001 {
		t.Fatalf("events=%d truncated=%v, want 12001 and false", len(events), truncated)
	}
	r := aggregateAnalytics(events, now.Add(-time.Hour), now)
	if r.Requests != 12001 || r.Errors5xx != 1200 || r.Errors4xx != 1 || r.Visitors != 301 {
		t.Errorf("totals: requests=%d 5xx=%d 4xx=%d visitors=%d", r.Requests, r.Errors5xx, r.Errors4xx, r.Visitors)
	}
	if r.TopRoutes[0].Key != "api" || r.TopCountries[0].Key != "US" || r.TopErrorPaths[0].Key != "/api/items" {
		t.Errorf("top lists: %+v %+v %+v", r.TopRoutes, r.TopCountries, r.TopErrorPaths)
	}
	if len(r.Backends) != 2 || r.Backends[0].Backend != "http://stable" || r.Backends[0].Share != 90 || r.Backends[1].ErrorRate != 100 {
		t.Errorf("backends: %+v", r.Backends)
	}
	if r.P95LatencyMs < 94 || r.P95LatencyMs > 95 {
		t.Errorf("p95 = %v", r.P95LatencyMs)
	}

	// Filters.
	events, _, _ = readAnalytics(context.Background(), url, "goma:analytics", now.Add(-time.Hour), "gw-2", "")
	if len(events) != 1 {
		t.Errorf("gateway filter: %d events", len(events))
	}

	// Wrong password.
	if _, _, err := readAnalytics(context.Background(), "redis://:nope@"+ln.Addr().String(), "s", now, "", ""); err == nil || !strings.Contains(err.Error(), "AUTH") {
		t.Errorf("bad password: %v", err)
	}
}

func TestPrevStreamID(t *testing.T) {
	for in, want := range map[string]string{"5-3": "5-2", "5-0": "4-18446744073709551615", "0-0": "0-0"} {
		if got := prevStreamID(in); got != want {
			t.Errorf("prevStreamID(%s) = %s, want %s", in, got, want)
		}
	}
}
