// Command api serves only the book list with Delb's own handler and session
// check, and holds the load generator and the SQL timings of the comparison.
//
//	api serve DB PORT [uncorrelated|ungrouped|group-only]
//	api cookie TOKEN
//	api load URL COOKIE CLIENTS SECONDS
//	api sql DB USER RUNS QUERY_FILE...
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/db"
)

// secret signs the test cookies only. It protects nothing.
const secret = "blood-experiment-test-secret-0000"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 3 && args[0] == "serve":
		return serve(args[1], args[2], "")
	case len(args) == 4 && args[0] == "serve" && (args[3] == "uncorrelated" || args[3] == "ungrouped" || args[3] == "group-only"):
		return serve(args[1], args[2], args[3])
	case len(args) == 2 && args[0] == "cookie":
		fmt.Println(auth.SessionCookieName(false) + "=" + auth.SignCookieValue(args[1], secret))
		return nil
	case len(args) == 5 && args[0] == "load":
		clients, err := strconv.Atoi(args[3])
		if err != nil {
			return err
		}
		seconds, err := strconv.ParseFloat(args[4], 64)
		if err != nil {
			return err
		}
		return load(args[1], args[2], clients, time.Duration(seconds*float64(time.Second)))
	case len(args) >= 5 && args[0] == "sql":
		runs, err := strconv.Atoi(args[3])
		if err != nil {
			return err
		}
		return timeSQL(args[1], args[2], runs, args[4:])
	}
	return fmt.Errorf("unknown arguments")
}

func serve(path, port, control string) error {
	opened, err := db.Open(context.Background(), "file:"+path)
	if err != nil {
		return err
	}
	pool := opened.DB
	if control != "" {
		if pool, err = openRewritten(path, opened.DB.Driver(), control != "uncorrelated", control == "group-only"); err != nil {
			return err
		}
	}
	logger := slog.New(slog.DiscardHandler)
	origin := "http://127.0.0.1:" + port
	authSvc := auth.NewService(auth.ServiceOptions{DB: pool, Secret: secret, BaseURL: origin, Logger: logger})
	mux := http.NewServeMux()
	books.NewService(books.ServiceOptions{DB: pool, AuthService: authSvc, Logger: logger}).RegisterRoutes(mux)
	return http.ListenAndServe("127.0.0.1:"+port, mux)
}

// load keeps clients connections busy and prints one tab-separated line:
// requests/s, p50, p95 and p99 in milliseconds, failures, bytes per response.
func load(url, cookie string, clients int, length time.Duration) error {
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: clients, DisableCompression: true}}
	results := make([][]time.Duration, clients)
	failures := make([]int, clients)
	var size int64
	var once sync.Once
	var wg sync.WaitGroup
	start := time.Now()
	for i := range clients {
		wg.Go(func() {
			for time.Since(start) < length {
				req, err := http.NewRequest(http.MethodGet, url, nil)
				if err != nil {
					failures[i]++
					return
				}
				req.Header.Set("Cookie", cookie)
				begin := time.Now()
				resp, err := client.Do(req)
				if err != nil {
					failures[i]++
					continue
				}
				n, err := io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				if err != nil || resp.StatusCode != http.StatusOK {
					failures[i]++
					continue
				}
				results[i] = append(results[i], time.Since(begin))
				once.Do(func() { size = n })
			}
		})
	}
	wg.Wait()
	elapsed := time.Since(start)
	all := slices.Concat(results...)
	if len(all) == 0 {
		return fmt.Errorf("no request succeeded")
	}
	slices.Sort(all)
	ms := func(p float64) float64 { return float64(all[int(p*float64(len(all)-1))]) / 1e6 }
	failed := 0
	for _, f := range failures {
		failed += f
	}
	fmt.Printf("%.1f\t%.3f\t%.3f\t%.3f\t%d\t%d\n", float64(len(all))/elapsed.Seconds(), ms(.5), ms(.95), ms(.99), failed, size)
	return nil
}

// timeSQL runs each query on one connection and prints its median time. USER in
// a query stands for the account ID.
func timeSQL(path, user string, runs int, files []string) error {
	opened, err := db.Open(context.Background(), "file:"+path)
	if err != nil {
		return err
	}
	opened.DB.SetMaxOpenConns(1)
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		query := strings.ReplaceAll(string(text), "USER", user)
		var times []time.Duration
		count := 0
		for range runs + 1 {
			begin := time.Now()
			rows, err := opened.DB.Query(query)
			if err != nil {
				return err
			}
			columns, err := rows.Columns()
			if err != nil {
				return err
			}
			cells, targets := make([]any, len(columns)), make([]any, len(columns))
			for i := range cells {
				targets[i] = &cells[i]
			}
			count = 0
			for rows.Next() {
				if err := rows.Scan(targets...); err != nil {
					return err
				}
				count++
			}
			if err := rows.Err(); err != nil {
				return err
			}
			times = append(times, time.Since(begin))
		}
		times = times[1:]
		slices.Sort(times)
		fmt.Printf("%s\t%.3f\t%d rows\n", file, float64(times[len(times)/2])/1e6, count)
	}
	return nil
}
