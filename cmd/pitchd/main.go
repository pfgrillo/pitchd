package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/pfgrillo/pitchd/internal/mcp"
	"github.com/pfgrillo/pitchd/internal/store"
	"github.com/pfgrillo/pitchd/internal/tui"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage()
		os.Exit(0)
	}

	switch args[0] {
	case "tui":
		cmdTUI()
	case "mcp":
		cmdMCP()
	case "serve":
		cmdServe(args[1:])
	case "search":
		cmdSearch(args[1:])
	case "stats":
		cmdStats()
	case "pipeline":
		cmdPipeline(args[1:])
	case "profile":
		cmdProfile(args[1:])
	case "setup":
		cmdSetup(args[1:])
	case "version", "-v", "--version":
		fmt.Println("pitchd v0.1.0")
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`pitchd — freelance pipeline assistant for AI coding agents

Usage:
  pitchd tui                    Launch terminal UI
  pitchd mcp                    Start MCP stdio server (for Claude Code, Cursor, etc.)
  pitchd serve [--port 7438]    Start HTTP API server
  pitchd search <query>         Search leads
  pitchd stats                  Show pipeline stats
  pitchd pipeline [status]      List leads by stage
  pitchd profile set <flags>    Set your freelancer profile
  pitchd profile get            Print current profile
  pitchd setup <agent>          Print MCP config for an agent
  pitchd version                Print version
`)
}

func openDB() *store.DB {
	db, err := store.Open(store.DataDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return db
}

// ── mcp ──────────────────────────────────────

func cmdMCP() {
	db := openDB()
	defer db.Close()
	srv := mcp.New(db)
	if err := srv.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// ── serve ─────────────────────────────────────

func cmdServe(args []string) {
	port := "7438"
	for i, a := range args {
		if (a == "--port" || a == "-p") && i+1 < len(args) {
			port = args[i+1]
		}
	}

	db := openDB()
	defer db.Close()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /pipeline", func(w http.ResponseWriter, r *http.Request) {
		stats, err := db.PipelineStats()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats)
	})

	mux.HandleFunc("GET /leads", func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		if status == "" {
			status = "new"
		}
		leads, err := db.ListLeadsByStatus(status)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(leads)
	})

	mux.HandleFunc("GET /leads/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		if q == "" {
			http.Error(w, "q param required", 400)
			return
		}
		leads, err := db.SearchLeads(q, 20)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(leads)
	})

	mux.HandleFunc("GET /followups/due", func(w http.ResponseWriter, r *http.Request) {
		due, err := db.DueFollowups()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(due)
	})

	fmt.Fprintf(os.Stderr, "pitchd HTTP API on :%s\n", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// ── search ────────────────────────────────────

func cmdSearch(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pitchd search <query>")
		os.Exit(1)
	}
	db := openDB()
	defer db.Close()

	leads, err := db.SearchLeads(args[0], 20)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(leads) == 0 {
		fmt.Println("No results.")
		return
	}
	fmt.Printf("%-4s  %-30s  %-20s  %-12s  score\n", "id", "company", "stack", "status")
	fmt.Println(strings.Repeat("─", 75))
	for _, l := range leads {
		fmt.Printf("%-4d  %-30s  %-20s  %-12s  %d\n", l.ID, l.Company, l.TechStack, l.Status, l.Score)
	}
}

// ── stats ─────────────────────────────────────

func cmdStats() {
	db := openDB()
	defer db.Close()

	stats, err := db.PipelineStats()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	due, _ := db.DueFollowups()

	stages := []string{"new", "contacted", "replied", "proposed", "won", "lost", "discarded"}
	fmt.Println("── pitchd pipeline ─────────────")
	total := 0
	for _, s := range stages {
		n := stats[s]
		total += n
		bar := strings.Repeat("█", n)
		if n == 0 {
			bar = "·"
		}
		fmt.Printf("  %-12s %3d  %s\n", s, n, bar)
	}
	fmt.Println("───────────────────────────────")
	fmt.Printf("  %-12s %3d\n", "total", total)
	fmt.Printf("\n  follow-ups due: %d\n", len(due))

	if c := stats["contacted"]; c > 0 && stats["replied"] > 0 {
		fmt.Printf("  reply rate    : %d%%\n", 100*stats["replied"]/c)
	}
	if p := stats["proposed"]; p > 0 && stats["won"] > 0 {
		fmt.Printf("  close rate    : %d%%\n", 100*stats["won"]/p)
	}
}

// ── pipeline ──────────────────────────────────

func cmdPipeline(args []string) {
	status := "new"
	if len(args) > 0 {
		status = args[0]
	}
	db := openDB()
	defer db.Close()

	leads, err := db.ListLeadsByStatus(status)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("── %s (%d) ─────────────────────\n", status, len(leads))
	for _, l := range leads {
		fmt.Printf("  %-4d  %-28s  score=%-2d  %s\n", l.ID, l.Company, l.Score, l.TechStack)
	}
}

// ── profile ───────────────────────────────────

func cmdProfile(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pitchd profile [set|get]")
		os.Exit(1)
	}
	db := openDB()
	defer db.Close()

	switch args[0] {
	case "get":
		p, err := db.GetProfile()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Name      : %s\nTitle     : %s\nSkills    : %s\nBio       : %s\nPortfolio : %s\nRate (EUR): %.0f\nTimezone  : %s\n",
			p.Name, p.Title, p.Skills, p.Bio, p.Portfolio, p.RateEUR, p.Timezone)

	case "set":
		p := store.Profile{}
		flags := parseFlags(args[1:])
		p.Name = flags["name"]
		p.Title = flags["title"]
		p.Skills = flags["skills"]
		p.Bio = flags["bio"]
		p.Portfolio = flags["portfolio"]
		if r := flags["rate"]; r != "" {
			p.RateEUR, _ = strconv.ParseFloat(r, 64)
		}
		p.Timezone = flags["timezone"]
		if err := db.UpsertProfile(p); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Profile saved.")
	}
}

// ── setup ─────────────────────────────────────

func cmdSetup(args []string) {
	agent := "any"
	if len(args) > 0 {
		agent = args[0]
	}
	bin, _ := os.Executable()

	switch agent {
	case "claude-code":
		fmt.Printf(`Add to ~/.claude.json:

{
  "mcpServers": {
    "pitchd": {
      "command": "%s",
      "args": ["mcp"]
    }
  }
}

Then restart Claude Code.
`, bin)
	case "cursor":
		fmt.Printf(`Add to your Cursor MCP settings:

{
  "mcpServers": {
    "pitchd": {
      "command": "%s",
      "args": ["mcp"]
    }
  }
}
`, bin)
	case "opencode":
		fmt.Printf("opencode mcp add pitchd \"%s mcp\"\n", bin)
	default:
		fmt.Printf("MCP stdio command: %s mcp\nSee your agent's MCP docs to register it.\n", bin)
	}
}

// ── helpers ───────────────────────────────────

// parseFlags parses --key value and --key=value pairs.
func parseFlags(args []string) map[string]string {
	out := make(map[string]string)
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			continue
		}
		a = strings.TrimPrefix(a, "--")
		if idx := strings.IndexByte(a, '='); idx >= 0 {
			out[a[:idx]] = a[idx+1:]
		} else if i+1 < len(args) {
			out[a] = args[i+1]
			i++
		}
	}
	return out
}

// ── tui ──────────────────────────────────────

func cmdTUI() {
	db := openDB()
	defer db.Close()
	if err := tui.Run(db); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
