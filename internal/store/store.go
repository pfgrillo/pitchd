package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// DB wraps sql.DB and holds the path for reference.
type DB struct {
	*sql.DB
	Path string
}

// Open opens (or creates) the pitchd SQLite database at the given dir.
func Open(dataDir string) (*DB, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	path := filepath.Join(dataDir, "pitchd.db")
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if err := migrate(db); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return &DB{DB: db, Path: path}, nil
}

// DataDir returns the default data directory (~/.pitchd).
func DataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".pitchd")
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(schema)
	return err
}

// schema defines all tables and FTS5 virtual tables.
const schema = `
-- ─────────────────────────────────────────────
-- Leads: companies and contacts you want to reach
-- ─────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS leads (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	company     TEXT    NOT NULL,
	contact     TEXT,                      -- name of the person
	role        TEXT,                      -- their job title
	email       TEXT,
	linkedin    TEXT,
	website     TEXT,
	industry    TEXT,
	location    TEXT,
	tech_stack  TEXT,                      -- comma-separated: "Angular,Node,AWS"
	pain_points TEXT,                      -- freeform notes on their problems
	source      TEXT,                      -- how you found them: linkedin/github/referral
	score       INTEGER DEFAULT 0,         -- 1-5 fit rating
	status      TEXT NOT NULL DEFAULT 'new',
	             -- new | contacted | replied | proposed | won | lost | discarded
	tags        TEXT,                      -- comma-separated
	notes       TEXT,
	created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- FTS5 index over leads for full-text search
CREATE VIRTUAL TABLE IF NOT EXISTS leads_fts USING fts5(
	company,
	contact,
	industry,
	location,
	tech_stack,
	pain_points,
	tags,
	notes,
	content='leads',
	content_rowid='id'
);

CREATE TRIGGER IF NOT EXISTS leads_ai AFTER INSERT ON leads BEGIN
	INSERT INTO leads_fts(rowid, company, contact, industry, location, tech_stack, pain_points, tags, notes)
	VALUES (new.id, new.company, new.contact, new.industry, new.location, new.tech_stack, new.pain_points, new.tags, new.notes);
END;

CREATE TRIGGER IF NOT EXISTS leads_au AFTER UPDATE ON leads BEGIN
	INSERT INTO leads_fts(leads_fts, rowid, company, contact, industry, location, tech_stack, pain_points, tags, notes)
	VALUES ('delete', old.id, old.company, old.contact, old.industry, old.location, old.tech_stack, old.pain_points, old.tags, old.notes);
	INSERT INTO leads_fts(rowid, company, contact, industry, location, tech_stack, pain_points, tags, notes)
	VALUES (new.id, new.company, new.contact, new.industry, new.location, new.tech_stack, new.pain_points, new.tags, new.notes);
END;

CREATE TRIGGER IF NOT EXISTS leads_ad AFTER DELETE ON leads BEGIN
	INSERT INTO leads_fts(leads_fts, rowid, company, contact, industry, location, tech_stack, pain_points, tags, notes)
	VALUES ('delete', old.id, old.company, old.contact, old.industry, old.location, old.tech_stack, old.pain_points, old.tags, old.notes);
END;

-- ─────────────────────────────────────────────
-- Outreach: every message thread with a lead
-- ─────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS outreach (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	lead_id     INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
	channel     TEXT NOT NULL DEFAULT 'email',  -- email | linkedin | twitter | call
	direction   TEXT NOT NULL DEFAULT 'out',    -- out | in
	subject     TEXT,
	body        TEXT NOT NULL,
	sentiment   TEXT,  -- positive | neutral | negative | no-reply (for replies)
	sent_at     TEXT,
	created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- ─────────────────────────────────────────────
-- Follow-ups: scheduled next touches
-- ─────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS followups (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	lead_id     INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
	due_at      TEXT NOT NULL,
	note        TEXT,
	done        INTEGER NOT NULL DEFAULT 0,
	created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- ─────────────────────────────────────────────
-- Proposals: scoped engagements
-- ─────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS proposals (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	lead_id       INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
	title         TEXT NOT NULL,
	problem       TEXT,
	solution      TEXT,
	deliverables  TEXT,
	tech_stack    TEXT,
	timeline_days INTEGER,
	budget_eur    REAL,
	status        TEXT NOT NULL DEFAULT 'draft',
	               -- draft | sent | negotiating | accepted | rejected
	version       INTEGER NOT NULL DEFAULT 1,
	notes         TEXT,
	created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

-- ─────────────────────────────────────────────
-- Sessions: prospecting session journal
-- ─────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS sessions (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	goal         TEXT,
	summary      TEXT,
	leads_added  INTEGER DEFAULT 0,
	msgs_sent    INTEGER DEFAULT 0,
	started_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	ended_at     TEXT
);

-- ─────────────────────────────────────────────
-- Profile: your freelancer profile (one row)
-- ─────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS profile (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	name        TEXT,
	title       TEXT,
	skills      TEXT,   -- comma-separated: "Angular,TypeScript,Go,AWS"
	bio         TEXT,   -- 2-3 sentence pitch
	portfolio   TEXT,   -- URL or freeform
	rate_eur    REAL,
	timezone    TEXT,
	created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
	updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
`

// ─────────────────────────────────────────────
// Lead types and queries
// ─────────────────────────────────────────────

// Lead represents a prospect.
type Lead struct {
	ID         int64
	Company    string
	Contact    string
	Role       string
	Email      string
	LinkedIn   string
	Website    string
	Industry   string
	Location   string
	TechStack  string
	PainPoints string
	Source     string
	Score      int
	Status     string
	Tags       string
	Notes      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// SaveLeadParams holds input for saving a new lead.
type SaveLeadParams struct {
	Company    string
	Contact    string
	Role       string
	Email      string
	LinkedIn   string
	Website    string
	Industry   string
	Location   string
	TechStack  string
	PainPoints string
	Source     string
	Tags       string
	Notes      string
}

// SaveLead inserts a new lead and returns its ID.
func (db *DB) SaveLead(p SaveLeadParams) (int64, error) {
	res, err := db.Exec(`
		INSERT INTO leads (company, contact, role, email, linkedin, website, industry,
		                   location, tech_stack, pain_points, source, tags, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Company, p.Contact, p.Role, p.Email, p.LinkedIn, p.Website,
		p.Industry, p.Location, p.TechStack, p.PainPoints, p.Source, p.Tags, p.Notes,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SearchLeads runs FTS5 search over leads.
func (db *DB) SearchLeads(query string, limit int) ([]Lead, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := db.Query(`
		SELECT l.id, l.company, l.contact, l.role, l.email, l.linkedin, l.website,
		       l.industry, l.location, l.tech_stack, l.pain_points, l.source,
		       l.score, l.status, l.tags, l.notes, l.created_at, l.updated_at
		FROM leads l
		JOIN leads_fts fts ON fts.rowid = l.id
		WHERE leads_fts MATCH ?
		ORDER BY rank
		LIMIT ?`, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLeads(rows)
}

// GetLead fetches a single lead by ID.
func (db *DB) GetLead(id int64) (*Lead, error) {
	row := db.QueryRow(`
		SELECT id, company, contact, role, email, linkedin, website, industry,
		       location, tech_stack, pain_points, source, score, status, tags,
		       notes, created_at, updated_at
		FROM leads WHERE id = ?`, id)
	leads, err := scanLeads(&singleRow{row})
	if err != nil {
		return nil, err
	}
	if len(leads) == 0 {
		return nil, fmt.Errorf("lead %d not found", id)
	}
	return &leads[0], nil
}

// UpdateLeadStatus changes the funnel status of a lead.
func (db *DB) UpdateLeadStatus(id int64, status string) error {
	_, err := db.Exec(`
		UPDATE leads SET status = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?`, status, id)
	return err
}

// ScoreLead sets the fit score (1–5).
func (db *DB) ScoreLead(id int64, score int) error {
	if score < 1 || score > 5 {
		return fmt.Errorf("score must be 1–5, got %d", score)
	}
	_, err := db.Exec(`
		UPDATE leads SET score = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?`, score, id)
	return err
}

// ListLeadsByStatus returns all leads in a given funnel stage.
func (db *DB) ListLeadsByStatus(status string) ([]Lead, error) {
	rows, err := db.Query(`
		SELECT id, company, contact, role, email, linkedin, website, industry,
		       location, tech_stack, pain_points, source, score, status, tags,
		       notes, created_at, updated_at
		FROM leads WHERE status = ? ORDER BY score DESC, updated_at DESC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLeads(rows)
}

// ─────────────────────────────────────────────
// Outreach queries
// ─────────────────────────────────────────────

// Outreach represents one message in a thread.
type Outreach struct {
	ID        int64
	LeadID    int64
	Channel   string
	Direction string
	Subject   string
	Body      string
	Sentiment string
	SentAt    string
	CreatedAt time.Time
}

// LogOutreach saves an outbound message.
func (db *DB) LogOutreach(leadID int64, channel, subject, body string) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.Exec(`
		INSERT INTO outreach (lead_id, channel, direction, subject, body, sent_at)
		VALUES (?, ?, 'out', ?, ?, ?)`,
		leadID, channel, subject, body, now,
	)
	if err != nil {
		return 0, err
	}
	// Auto-advance lead status to contacted
	_ = db.UpdateLeadStatus(leadID, "contacted")
	return res.LastInsertId()
}

// LogReply saves an inbound reply.
func (db *DB) LogReply(leadID int64, channel, body, sentiment string) (int64, error) {
	res, err := db.Exec(`
		INSERT INTO outreach (lead_id, channel, direction, body, sentiment)
		VALUES (?, ?, 'in', ?, ?)`,
		leadID, channel, body, sentiment,
	)
	if err != nil {
		return 0, err
	}
	_ = db.UpdateLeadStatus(leadID, "replied")
	return res.LastInsertId()
}

// GetOutreachThread returns all messages for a lead ordered chronologically.
func (db *DB) GetOutreachThread(leadID int64) ([]Outreach, error) {
	rows, err := db.Query(`
		SELECT id, lead_id, channel, direction, COALESCE(subject,''), body,
		       COALESCE(sentiment,''), COALESCE(sent_at,''), created_at
		FROM outreach WHERE lead_id = ? ORDER BY created_at ASC`, leadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Outreach
	for rows.Next() {
		var o Outreach
		var createdStr string
		if err := rows.Scan(&o.ID, &o.LeadID, &o.Channel, &o.Direction,
			&o.Subject, &o.Body, &o.Sentiment, &o.SentAt, &createdStr); err != nil {
			return nil, err
		}
		o.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
		out = append(out, o)
	}
	return out, rows.Err()
}

// ScheduleFollowup creates a follow-up reminder.
func (db *DB) ScheduleFollowup(leadID int64, daysFromNow int, note string) (int64, error) {
	due := time.Now().UTC().AddDate(0, 0, daysFromNow).Format(time.RFC3339)
	res, err := db.Exec(`
		INSERT INTO followups (lead_id, due_at, note) VALUES (?, ?, ?)`,
		leadID, due, note,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DueFollowup represents a single overdue follow-up.
type DueFollowup struct {
	ID      int64
	LeadID  int64
	Company string
	DueAt   string
	Note    string
}

// DueFollowups returns all pending follow-ups due on or before now.
func (db *DB) DueFollowups() ([]DueFollowup, error) {
	rows, err := db.Query(`
		SELECT f.id, f.lead_id, l.company, f.due_at, COALESCE(f.note,'')
		FROM followups f JOIN leads l ON l.id = f.lead_id
		WHERE f.done = 0 AND f.due_at <= strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		ORDER BY f.due_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DueFollowup
	for rows.Next() {
		var r DueFollowup
		if err := rows.Scan(&r.ID, &r.LeadID, &r.Company, &r.DueAt, &r.Note); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ─────────────────────────────────────────────
// Proposal queries
// ─────────────────────────────────────────────

// Proposal holds a scoped engagement.
type Proposal struct {
	ID           int64
	LeadID       int64
	Title        string
	Problem      string
	Solution     string
	Deliverables string
	TechStack    string
	TimelineDays int
	BudgetEUR    float64
	Status       string
	Version      int
	Notes        string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// SaveProposal inserts a new proposal draft.
func (db *DB) SaveProposal(leadID int64, title, problem, solution, deliverables, techStack, notes string, timelineDays int, budgetEUR float64) (int64, error) {
	res, err := db.Exec(`
		INSERT INTO proposals (lead_id, title, problem, solution, deliverables,
		                       tech_stack, timeline_days, budget_eur, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		leadID, title, problem, solution, deliverables, techStack, timelineDays, budgetEUR, notes,
	)
	if err != nil {
		return 0, err
	}
	_ = db.UpdateLeadStatus(leadID, "proposed")
	return res.LastInsertId()
}

// UpdateProposalStatus updates a proposal's funnel status.
func (db *DB) UpdateProposalStatus(id int64, status string) error {
	_, err := db.Exec(`
		UPDATE proposals SET status = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE id = ?`, status, id)
	return err
}

// ─────────────────────────────────────────────
// Stats / pipeline
// ─────────────────────────────────────────────

// PipelineStats returns lead counts per funnel stage.
func (db *DB) PipelineStats() (map[string]int, error) {
	rows, err := db.Query(`SELECT status, COUNT(*) FROM leads GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		out[status] = count
	}
	return out, rows.Err()
}

// ─────────────────────────────────────────────
// Profile
// ─────────────────────────────────────────────

// Profile holds your freelancer profile.
type Profile struct {
	Name      string
	Title     string
	Skills    string
	Bio       string
	Portfolio string
	RateEUR   float64
	Timezone  string
}

// GetProfile returns the singleton profile row.
func (db *DB) GetProfile() (*Profile, error) {
	row := db.QueryRow(`
		SELECT COALESCE(name,''), COALESCE(title,''), COALESCE(skills,''),
		       COALESCE(bio,''), COALESCE(portfolio,''), COALESCE(rate_eur,0),
		       COALESCE(timezone,'')
		FROM profile WHERE id = 1`)
	var p Profile
	err := row.Scan(&p.Name, &p.Title, &p.Skills, &p.Bio, &p.Portfolio, &p.RateEUR, &p.Timezone)
	if err == sql.ErrNoRows {
		return &Profile{}, nil
	}
	return &p, err
}

// UpsertProfile saves (inserts or replaces) the profile.
func (db *DB) UpsertProfile(p Profile) error {
	_, err := db.Exec(`
		INSERT INTO profile (id, name, title, skills, bio, portfolio, rate_eur, timezone)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		  name=excluded.name, title=excluded.title, skills=excluded.skills,
		  bio=excluded.bio, portfolio=excluded.portfolio, rate_eur=excluded.rate_eur,
		  timezone=excluded.timezone,
		  updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now')`,
		p.Name, p.Title, p.Skills, p.Bio, p.Portfolio, p.RateEUR, p.Timezone,
	)
	return err
}

// ─────────────────────────────────────────────
// Session
// ─────────────────────────────────────────────

// StartSession opens a new prospecting session.
func (db *DB) StartSession(goal string) (int64, error) {
	res, err := db.Exec(`INSERT INTO sessions (goal) VALUES (?)`, goal)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EndSession closes a session with a summary.
func (db *DB) EndSession(id int64, summary string, leadsAdded, msgsSent int) error {
	_, err := db.Exec(`
		UPDATE sessions SET summary=?, leads_added=?, msgs_sent=?,
		ended_at=strftime('%Y-%m-%dT%H:%M:%SZ','now')
		WHERE id=?`, summary, leadsAdded, msgsSent, id)
	return err
}

// ─────────────────────────────────────────────
// Internal scan helpers
// ─────────────────────────────────────────────

type scanner interface {
	Scan(dest ...any) error
}

type rowsScanner struct{ *sql.Rows }

func (r *rowsScanner) next() bool { return r.Rows.Next() }

type singleRow struct{ *sql.Row }

func (s *singleRow) Scan(dest ...any) error { return s.Row.Scan(dest...) }

func scanLeads(rows scanner) ([]Lead, error) {
	switch r := rows.(type) {
	case *sql.Rows:
		var leads []Lead
		for r.Next() {
			l, err := scanLead(r)
			if err != nil {
				return nil, err
			}
			leads = append(leads, l)
		}
		return leads, r.Err()
	case *singleRow:
		l, err := scanLead(r)
		if err == sql.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return []Lead{l}, nil
	default:
		return nil, fmt.Errorf("unsupported scanner type")
	}
}

func scanLead(s scanner) (Lead, error) {
	var l Lead
	var createdStr, updatedStr string
	err := s.Scan(
		&l.ID, &l.Company, &l.Contact, &l.Role, &l.Email, &l.LinkedIn,
		&l.Website, &l.Industry, &l.Location, &l.TechStack, &l.PainPoints,
		&l.Source, &l.Score, &l.Status, &l.Tags, &l.Notes,
		&createdStr, &updatedStr,
	)
	if err != nil {
		return l, err
	}
	l.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	l.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return l, nil
}
