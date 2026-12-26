package usage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"text/tabwriter"
	"time"
)

// Row sums the log for one adapter.
type Row struct {
	Adapter      string
	Requests     int
	Errors       int
	CacheHits    int
	InputTokens  int
	OutputTokens int
	TotalMillis  int64
}

// Summarize reads dir/usage.jsonl and sums entries since since, per adapter.
func Summarize(dir string, since time.Time) ([]Row, error) {
	f, err := os.Open(filepath.Join(dir, "usage.jsonl"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows := map[string]*Row{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Time.Before(since) {
			continue
		}
		name := e.Adapter
		if name == "" {
			name = "(none)"
		}
		r, ok := rows[name]
		if !ok {
			r = &Row{Adapter: name}
			rows[name] = r
		}
		r.Requests++
		if e.Status >= 400 {
			r.Errors++
		}
		if e.Cache == "hit" {
			r.CacheHits++
		}
		r.InputTokens += e.InputTokens
		r.OutputTokens += e.OutputTokens
		r.TotalMillis += e.Millis
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Requests > out[j].Requests })
	return out, sc.Err()
}

// Print writes rows as a table.
func Print(w io.Writer, rows []Row) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ADAPTER\tREQUESTS\tERRORS\tCACHE HITS\tTOKENS IN\tTOKENS OUT\tAVG TIME")
	for _, r := range rows {
		avg := time.Duration(0)
		if r.Requests > 0 {
			avg = time.Duration(r.TotalMillis/int64(r.Requests)) * time.Millisecond
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%s\n", r.Adapter, r.Requests, r.Errors, r.CacheHits, r.InputTokens, r.OutputTokens, avg.Round(10*time.Millisecond))
	}
	tw.Flush()
}
