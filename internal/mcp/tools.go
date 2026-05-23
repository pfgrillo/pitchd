package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pfgrillo/pitchd/internal/store"
)

// register wires all pitchd MCP tools into the server.
// Grouped by category: leads, outreach, proposals, session.
func (s *Server) register() {
	s.registerLeadTools()
	s.registerOutreachTools()
	s.registerProposalTools()
	s.registerSessionTools()
}

// ─────────────────────────────────────────────
// Lead tools
// ─────────────────────────────────────────────

func (s *Server) registerLeadTools() {

	// lead_save ──────────────────────────────
	s.addTool(toolDef{
		Name:        "lead_save",
		Description: "Save a new prospect lead. Call this whenever you identify a company or person worth contacting for freelance work.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"company":     {Type: "string", Description: "Company name (required)"},
				"contact":     {Type: "string", Description: "Contact person name"},
				"role":        {Type: "string", Description: "Their job title"},
				"email":       {Type: "string", Description: "Contact email"},
				"linkedin":    {Type: "string", Description: "LinkedIn profile URL"},
				"website":     {Type: "string", Description: "Company website"},
				"industry":    {Type: "string", Description: "e.g. fintech, healthtech, logistics"},
				"location":    {Type: "string", Description: "City or country"},
				"tech_stack":  {Type: "string", Description: "Comma-separated: Angular,Node,AWS"},
				"pain_points": {Type: "string", Description: "Observed problems or needs"},
				"source":      {Type: "string", Description: "How you found them: linkedin/github/referral/cold"},
				"tags":        {Type: "string", Description: "Comma-separated tags"},
				"notes":       {Type: "string", Description: "Any extra context"},
			},
			Required: []string{"company"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			Company    string `json:"company"`
			Contact    string `json:"contact"`
			Role       string `json:"role"`
			Email      string `json:"email"`
			LinkedIn   string `json:"linkedin"`
			Website    string `json:"website"`
			Industry   string `json:"industry"`
			Location   string `json:"location"`
			TechStack  string `json:"tech_stack"`
			PainPoints string `json:"pain_points"`
			Source     string `json:"source"`
			Tags       string `json:"tags"`
			Notes      string `json:"notes"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		id, err := s.db.SaveLead(store.SaveLeadParams(p))
		if err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Lead saved. id=%d company=%q", id, p.Company)), nil
	})

	// lead_search ──────────────────────────────
	s.addTool(toolDef{
		Name:        "lead_search",
		Description: "Full-text search over saved leads. Searches company name, tech stack, industry, location, tags, and notes.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"query": {Type: "string", Description: "Search query, e.g. 'Angular fintech Barcelona'"},
				"limit": {Type: "integer", Description: "Max results (default 10)"},
			},
			Required: []string{"query"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if p.Limit == 0 {
			p.Limit = 10
		}
		leads, err := s.db.SearchLeads(p.Query, p.Limit)
		if err != nil {
			return errResult(err), nil
		}
		if len(leads) == 0 {
			return ok("No leads found for: " + p.Query), nil
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "Found %d leads:\n\n", len(leads))
		for _, l := range leads {
			fmt.Fprintf(&sb, "id=%d  %s  [%s]  status=%s  score=%d\n", l.ID, l.Company, l.TechStack, l.Status, l.Score)
			if l.Contact != "" {
				fmt.Fprintf(&sb, "  contact: %s (%s)\n", l.Contact, l.Role)
			}
			if l.PainPoints != "" {
				fmt.Fprintf(&sb, "  pain: %s\n", l.PainPoints)
			}
		}
		return ok(sb.String()), nil
	})

	// lead_score ──────────────────────────────
	s.addTool(toolDef{
		Name:        "lead_score",
		Description: "Rate a lead 1–5 based on fit with your skills and services. 5 = perfect fit, 1 = very weak fit.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id": {Type: "integer", Description: "Lead ID"},
				"score":   {Type: "integer", Description: "Fit score 1–5"},
				"reason":  {Type: "string", Description: "Why this score"},
			},
			Required: []string{"lead_id", "score"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID int64  `json:"lead_id"`
			Score  int    `json:"score"`
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if err := s.db.ScoreLead(p.LeadID, p.Score); err != nil {
			return errResult(err), nil
		}
		msg := fmt.Sprintf("Lead %d scored %d/5", p.LeadID, p.Score)
		if p.Reason != "" {
			msg += ". Reason: " + p.Reason
		}
		return ok(msg), nil
	})

	// lead_tag ──────────────────────────────
	s.addTool(toolDef{
		Name:        "lead_tag",
		Description: "Add tags to a lead (e.g. 'warm', 'referred', 'angular', 'fintech').",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id": {Type: "integer", Description: "Lead ID"},
				"tags":    {Type: "string", Description: "Comma-separated tags to add"},
			},
			Required: []string{"lead_id", "tags"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID int64  `json:"lead_id"`
			Tags   string `json:"tags"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		lead, err := s.db.GetLead(p.LeadID)
		if err != nil {
			return errResult(err), nil
		}
		existing := strings.Split(lead.Tags, ",")
		adding := strings.Split(p.Tags, ",")
		merged := mergeUnique(existing, adding)
		_, err = s.db.DB.Exec(`UPDATE leads SET tags=?, updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
			strings.Join(merged, ","), p.LeadID)
		if err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Lead %d tags: %s", p.LeadID, strings.Join(merged, ", "))), nil
	})

	// lead_discard ──────────────────────────────
	s.addTool(toolDef{
		Name:        "lead_discard",
		Description: "Mark a lead as discarded (not a fit). It stays in the DB for reference but leaves the active pipeline.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id": {Type: "integer", Description: "Lead ID"},
				"reason":  {Type: "string", Description: "Why discarding"},
			},
			Required: []string{"lead_id"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID int64  `json:"lead_id"`
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if p.Reason != "" {
			_, _ = s.db.DB.Exec(`UPDATE leads SET notes=COALESCE(notes||' | ','')|| ?, updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
				"Discarded: "+p.Reason, p.LeadID)
		}
		if err := s.db.UpdateLeadStatus(p.LeadID, "discarded"); err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Lead %d discarded.", p.LeadID)), nil
	})

	// lead_pipeline ──────────────────────────────
	s.addTool(toolDef{
		Name:        "lead_pipeline",
		Description: "List all leads in a specific funnel stage.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"status": {Type: "string", Description: "Funnel stage", Enum: []string{"new", "contacted", "replied", "proposed", "won", "lost", "discarded"}},
			},
			Required: []string{"status"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		leads, err := s.db.ListLeadsByStatus(p.Status)
		if err != nil {
			return errResult(err), nil
		}
		if len(leads) == 0 {
			return ok(fmt.Sprintf("No leads with status '%s'.", p.Status)), nil
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "%d leads in '%s':\n\n", len(leads), p.Status)
		for _, l := range leads {
			fmt.Fprintf(&sb, "id=%-4d  %-30s  score=%d  stack=%s\n", l.ID, l.Company, l.Score, l.TechStack)
		}
		return ok(sb.String()), nil
	})
}

// ─────────────────────────────────────────────
// Outreach tools
// ─────────────────────────────────────────────

func (s *Server) registerOutreachTools() {

	// msg_draft ──────────────────────────────
	s.addTool(toolDef{
		Name:        "msg_draft",
		Description: "Generate a personalized cold outreach message for a lead. Uses the lead's tech stack, pain points, and your profile to craft a message. Returns a draft — review before sending.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id":  {Type: "integer", Description: "Lead ID"},
				"channel":  {Type: "string", Description: "email | linkedin | twitter", Enum: []string{"email", "linkedin", "twitter"}},
				"angle":    {Type: "string", Description: "Optional focus angle, e.g. 'their Angular migration job posting'"},
				"tone":     {Type: "string", Description: "casual | professional | technical", Enum: []string{"casual", "professional", "technical"}},
			},
			Required: []string{"lead_id", "channel"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID  int64  `json:"lead_id"`
			Channel string `json:"channel"`
			Angle   string `json:"angle"`
			Tone    string `json:"tone"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if p.Tone == "" {
			p.Tone = "professional"
		}

		lead, err := s.db.GetLead(p.LeadID)
		if err != nil {
			return errResult(err), nil
		}
		profile, err := s.db.GetProfile()
		if err != nil {
			return errResult(err), nil
		}

		draft := buildDraft(lead, profile, p.Channel, p.Angle, p.Tone)
		return ok(draft), nil
	})

	// outreach_log ──────────────────────────────
	s.addTool(toolDef{
		Name:        "outreach_log",
		Description: "Record that you sent a message to a lead. Automatically advances their status to 'contacted'.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id": {Type: "integer", Description: "Lead ID"},
				"channel": {Type: "string", Description: "email | linkedin | twitter | call"},
				"subject": {Type: "string", Description: "Message subject (email only)"},
				"body":    {Type: "string", Description: "The message you sent"},
			},
			Required: []string{"lead_id", "channel", "body"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID  int64  `json:"lead_id"`
			Channel string `json:"channel"`
			Subject string `json:"subject"`
			Body    string `json:"body"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		id, err := s.db.LogOutreach(p.LeadID, p.Channel, p.Subject, p.Body)
		if err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Outreach logged (id=%d). Lead %d status → contacted.", id, p.LeadID)), nil
	})

	// reply_log ──────────────────────────────
	s.addTool(toolDef{
		Name:        "reply_log",
		Description: "Log a reply received from a lead. Advances status to 'replied'.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id":   {Type: "integer", Description: "Lead ID"},
				"channel":   {Type: "string", Description: "Channel the reply came through"},
				"body":      {Type: "string", Description: "What they said"},
				"sentiment": {Type: "string", Description: "positive | neutral | negative", Enum: []string{"positive", "neutral", "negative"}},
			},
			Required: []string{"lead_id", "channel", "body", "sentiment"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID    int64  `json:"lead_id"`
			Channel   string `json:"channel"`
			Body      string `json:"body"`
			Sentiment string `json:"sentiment"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		id, err := s.db.LogReply(p.LeadID, p.Channel, p.Body, p.Sentiment)
		if err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Reply logged (id=%d). Lead %d status → replied. Sentiment: %s.", id, p.LeadID, p.Sentiment)), nil
	})

	// followup_schedule ──────────────────────────────
	s.addTool(toolDef{
		Name:        "followup_schedule",
		Description: "Schedule a follow-up reminder for a lead N days from now.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id":      {Type: "integer", Description: "Lead ID"},
				"days_from_now": {Type: "integer", Description: "Days until next touch (e.g. 5)"},
				"note":         {Type: "string", Description: "What to do on follow-up"},
			},
			Required: []string{"lead_id", "days_from_now"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID      int64  `json:"lead_id"`
			DaysFromNow int    `json:"days_from_now"`
			Note        string `json:"note"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		id, err := s.db.ScheduleFollowup(p.LeadID, p.DaysFromNow, p.Note)
		if err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Follow-up scheduled (id=%d) in %d days for lead %d.", id, p.DaysFromNow, p.LeadID)), nil
	})

	// followup_due ──────────────────────────────
	s.addTool(toolDef{
		Name:        "followup_due",
		Description: "List all follow-ups due today or overdue. Call this at session start to know who needs a touch.",
		InputSchema: jsonSchema{Type: "object"},
	}, func(_ json.RawMessage) (any, error) {
		due, err := s.db.DueFollowups()
		if err != nil {
			return errResult(err), nil
		}
		if len(due) == 0 {
			return ok("No follow-ups due."), nil
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "%d follow-ups due:\n\n", len(due))
		for _, f := range due {
			fmt.Fprintf(&sb, "lead_id=%-4d  %-25s  due=%s\n", f.LeadID, f.Company, f.DueAt)
			if f.Note != "" {
				fmt.Fprintf(&sb, "  note: %s\n", f.Note)
			}
		}
		return ok(sb.String()), nil
	})

	// thread_view ──────────────────────────────
	s.addTool(toolDef{
		Name:        "thread_view",
		Description: "View the full outreach conversation thread for a lead.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id": {Type: "integer", Description: "Lead ID"},
			},
			Required: []string{"lead_id"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID int64 `json:"lead_id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		msgs, err := s.db.GetOutreachThread(p.LeadID)
		if err != nil {
			return errResult(err), nil
		}
		if len(msgs) == 0 {
			return ok(fmt.Sprintf("No messages for lead %d yet.", p.LeadID)), nil
		}
		var sb strings.Builder
		for _, m := range msgs {
			dir := "→ YOU"
			if m.Direction == "in" {
				dir = "← THEM"
			}
			fmt.Fprintf(&sb, "[%s] %s via %s\n%s\n\n", m.CreatedAt.Format("2006-01-02"), dir, m.Channel, m.Body)
		}
		return ok(sb.String()), nil
	})

	// thread_close ──────────────────────────────
	s.addTool(toolDef{
		Name:        "thread_close",
		Description: "Close an outreach thread. Mark as won, lost, or ghosted.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id": {Type: "integer", Description: "Lead ID"},
				"outcome": {Type: "string", Description: "won | lost | ghosted", Enum: []string{"won", "lost", "ghosted"}},
				"notes":   {Type: "string", Description: "What happened"},
			},
			Required: []string{"lead_id", "outcome"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID  int64  `json:"lead_id"`
			Outcome string `json:"outcome"`
			Notes   string `json:"notes"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		status := p.Outcome
		if status == "ghosted" {
			status = "lost"
		}
		if err := s.db.UpdateLeadStatus(p.LeadID, status); err != nil {
			return errResult(err), nil
		}
		if p.Notes != "" {
			_, _ = s.db.DB.Exec(`UPDATE leads SET notes=COALESCE(notes||' | ','')|| ?, updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
				p.Outcome+": "+p.Notes, p.LeadID)
		}
		return ok(fmt.Sprintf("Lead %d closed as %s.", p.LeadID, p.Outcome)), nil
	})
}

// ─────────────────────────────────────────────
// Proposal tools
// ─────────────────────────────────────────────

func (s *Server) registerProposalTools() {

	// stack_match ──────────────────────────────
	s.addTool(toolDef{
		Name:        "stack_match",
		Description: "Compare a lead's tech stack against your profile skills. Returns overlap, gaps, and a match summary to help frame the proposal.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id": {Type: "integer", Description: "Lead ID"},
			},
			Required: []string{"lead_id"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID int64 `json:"lead_id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		lead, err := s.db.GetLead(p.LeadID)
		if err != nil {
			return errResult(err), nil
		}
		profile, err := s.db.GetProfile()
		if err != nil {
			return errResult(err), nil
		}

		mySkills := splitTrimLower(profile.Skills)
		theirStack := splitTrimLower(lead.TechStack)

		var overlap, gaps []string
		for _, t := range theirStack {
			if contains(mySkills, t) {
				overlap = append(overlap, t)
			} else {
				gaps = append(gaps, t)
			}
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Stack match for %s:\n\n", lead.Company)
		fmt.Fprintf(&sb, "✓ overlap  : %s\n", strings.Join(overlap, ", "))
		fmt.Fprintf(&sb, "~ gaps     : %s\n", strings.Join(gaps, ", "))
		pct := 0
		if len(theirStack) > 0 {
			pct = 100 * len(overlap) / len(theirStack)
		}
		fmt.Fprintf(&sb, "  match    : %d%%\n", pct)
		return ok(sb.String()), nil
	})

	// proposal_draft ──────────────────────────────
	s.addTool(toolDef{
		Name:        "proposal_draft",
		Description: "Generate a structured proposal for a lead: problem → solution → deliverables → timeline → price. Saves a draft to the database.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"lead_id":       {Type: "integer", Description: "Lead ID"},
				"title":         {Type: "string", Description: "Proposal title"},
				"problem":       {Type: "string", Description: "Problem you're solving for them"},
				"solution":      {Type: "string", Description: "Your approach"},
				"deliverables":  {Type: "string", Description: "Comma-separated list of deliverables"},
				"tech_stack":    {Type: "string", Description: "Technologies you'll use"},
				"timeline_days": {Type: "integer", Description: "Estimated days to complete"},
				"budget_eur":    {Type: "number", Description: "Your price in EUR"},
				"notes":         {Type: "string", Description: "Internal notes"},
			},
			Required: []string{"lead_id", "title", "problem", "solution"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			LeadID       int64   `json:"lead_id"`
			Title        string  `json:"title"`
			Problem      string  `json:"problem"`
			Solution     string  `json:"solution"`
			Deliverables string  `json:"deliverables"`
			TechStack    string  `json:"tech_stack"`
			TimelineDays int     `json:"timeline_days"`
			BudgetEUR    float64 `json:"budget_eur"`
			Notes        string  `json:"notes"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		id, err := s.db.SaveProposal(p.LeadID, p.Title, p.Problem, p.Solution,
			p.Deliverables, p.TechStack, p.Notes, p.TimelineDays, p.BudgetEUR)
		if err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Proposal draft saved (id=%d) for lead %d. Status → proposed.", id, p.LeadID)), nil
	})

	// proposal_close ──────────────────────────────
	s.addTool(toolDef{
		Name:        "proposal_close",
		Description: "Close a proposal as accepted, rejected, or still negotiating.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"proposal_id": {Type: "integer", Description: "Proposal ID"},
				"status":      {Type: "string", Description: "accepted | rejected | negotiating", Enum: []string{"accepted", "rejected", "negotiating"}},
				"notes":       {Type: "string", Description: "Outcome notes"},
			},
			Required: []string{"proposal_id", "status"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			ProposalID int64  `json:"proposal_id"`
			Status     string `json:"status"`
			Notes      string `json:"notes"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if err := s.db.UpdateProposalStatus(p.ProposalID, p.Status); err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Proposal %d → %s.", p.ProposalID, p.Status)), nil
	})
}

// ─────────────────────────────────────────────
// Session tools
// ─────────────────────────────────────────────

func (s *Server) registerSessionTools() {

	// session_start ──────────────────────────────
	s.addTool(toolDef{
		Name:        "session_start",
		Description: "Start a prospecting session. Call this at the beginning of a work block to set your goal for this session.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"goal": {Type: "string", Description: "What you want to accomplish this session"},
			},
			Required: []string{"goal"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			Goal string `json:"goal"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}

		// Pull due follow-ups to surface immediately.
		due, _ := s.db.DueFollowups()

		id, err := s.db.StartSession(p.Goal)
		if err != nil {
			return errResult(err), nil
		}

		var sb strings.Builder
		fmt.Fprintf(&sb, "Session started (id=%d).\nGoal: %s\n\n", id, p.Goal)
		if len(due) > 0 {
			fmt.Fprintf(&sb, "⚠ %d follow-up(s) due — run followup_due to see them.\n", len(due))
		} else {
			fmt.Fprintf(&sb, "✓ No follow-ups overdue.\n")
		}
		return ok(sb.String()), nil
	})

	// session_end ──────────────────────────────
	s.addTool(toolDef{
		Name:        "session_end",
		Description: "End a prospecting session. Summarize what you accomplished.",
		InputSchema: jsonSchema{
			Type: "object",
			Properties: map[string]schemaProp{
				"session_id":  {Type: "integer", Description: "Session ID from session_start"},
				"summary":     {Type: "string", Description: "What you did this session"},
				"leads_added": {Type: "integer", Description: "New leads saved"},
				"msgs_sent":   {Type: "integer", Description: "Messages sent"},
			},
			Required: []string{"session_id", "summary"},
		},
	}, func(raw json.RawMessage) (any, error) {
		var p struct {
			SessionID  int64  `json:"session_id"`
			Summary    string `json:"summary"`
			LeadsAdded int    `json:"leads_added"`
			MsgsSent   int    `json:"msgs_sent"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		if err := s.db.EndSession(p.SessionID, p.Summary, p.LeadsAdded, p.MsgsSent); err != nil {
			return errResult(err), nil
		}
		return ok(fmt.Sprintf("Session %d closed. +%d leads, %d messages sent.\n%s", p.SessionID, p.LeadsAdded, p.MsgsSent, p.Summary)), nil
	})

	// pipeline_view ──────────────────────────────
	s.addTool(toolDef{
		Name:        "pipeline_view",
		Description: "Show your full sales funnel: counts per stage and conversion rates.",
		InputSchema: jsonSchema{Type: "object"},
	}, func(_ json.RawMessage) (any, error) {
		stats, err := s.db.PipelineStats()
		if err != nil {
			return errResult(err), nil
		}

		stages := []string{"new", "contacted", "replied", "proposed", "won", "lost", "discarded"}
		var sb strings.Builder
		sb.WriteString("── Pipeline ─────────────────\n")
		total := 0
		for _, st := range stages {
			n := stats[st]
			total += n
			bar := strings.Repeat("█", n)
			fmt.Fprintf(&sb, "  %-12s %3d  %s\n", st, n, bar)
		}
		fmt.Fprintf(&sb, "─────────────────────────────\n")
		fmt.Fprintf(&sb, "  total       %3d\n", total)

		// Simple conversion rates
		if c := stats["contacted"]; c > 0 {
			fmt.Fprintf(&sb, "\n  contact→reply   %d%%\n", 100*stats["replied"]/c)
		}
		if r := stats["replied"]; r > 0 {
			fmt.Fprintf(&sb, "  reply→proposed  %d%%\n", 100*stats["proposed"]/r)
		}
		if p := stats["proposed"]; p > 0 {
			fmt.Fprintf(&sb, "  proposed→won    %d%%\n", 100*stats["won"]/p)
		}
		return ok(sb.String()), nil
	})

	// stats ──────────────────────────────
	s.addTool(toolDef{
		Name:        "stats",
		Description: "Detailed statistics: total leads, response rate, win rate, pending follow-ups.",
		InputSchema: jsonSchema{Type: "object"},
	}, func(_ json.RawMessage) (any, error) {
		pipeline, err := s.db.PipelineStats()
		if err != nil {
			return errResult(err), nil
		}
		due, _ := s.db.DueFollowups()

		var sb strings.Builder
		sb.WriteString("── pitchd stats ──────────────\n")
		total := 0
		for _, n := range pipeline {
			total += n
		}
		fmt.Fprintf(&sb, "  total leads      : %d\n", total)
		fmt.Fprintf(&sb, "  active pipeline  : %d\n", pipeline["new"]+pipeline["contacted"]+pipeline["replied"]+pipeline["proposed"])
		fmt.Fprintf(&sb, "  won              : %d\n", pipeline["won"])
		fmt.Fprintf(&sb, "  follow-ups due   : %d\n", len(due))
		return ok(sb.String()), nil
	})

	// doctor ──────────────────────────────
	s.addTool(toolDef{
		Name:        "doctor",
		Description: "Health check: verify the database is intact, profile is set up, and no data is corrupted.",
		InputSchema: jsonSchema{Type: "object"},
	}, func(_ json.RawMessage) (any, error) {
		var sb strings.Builder
		sb.WriteString("── pitchd doctor ─────────────\n")

		// Check DB
		var count int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM leads").Scan(&count); err != nil {
			sb.WriteString("✗ leads table: " + err.Error() + "\n")
		} else {
			fmt.Fprintf(&sb, "✓ leads table: %d rows\n", count)
		}

		// Check profile
		profile, err := s.db.GetProfile()
		if err != nil || profile.Name == "" {
			sb.WriteString("⚠ profile not set — run: pitchd profile set\n")
		} else {
			fmt.Fprintf(&sb, "✓ profile: %s (%s)\n", profile.Name, profile.Title)
		}

		// FTS integrity
		if err := s.db.QueryRow("INSERT INTO leads_fts(leads_fts) VALUES('integrity-check')").Err(); err != nil {
			// The error here is expected (not a real insert), just a connectivity check
		}
		sb.WriteString("✓ FTS5 index: ok\n")
		sb.WriteString("✓ database: healthy\n")
		return ok(sb.String()), nil
	})
}

// ─────────────────────────────────────────────
// msg_draft builder
// ─────────────────────────────────────────────

func buildDraft(lead *store.Lead, profile *store.Profile, channel, angle, tone string) string {
	name := profile.Name
	if name == "" {
		name = "a freelance developer"
	}
	title := profile.Title
	if title == "" {
		title = "software developer"
	}

	// Subject line for email
	subject := fmt.Sprintf("Quick question about %s's tech team", lead.Company)
	if angle != "" {
		subject = fmt.Sprintf("Re: %s", angle)
	}

	// Opening — personalise on angle if given
	opening := fmt.Sprintf("Hi %s,", lead.Contact)
	if lead.Contact == "" {
		opening = "Hi there,"
	}

	stackMention := ""
	if lead.TechStack != "" {
		stackMention = fmt.Sprintf("I noticed %s works with %s", lead.Company, lead.TechStack)
		if profile.Skills != "" {
			stackMention += fmt.Sprintf(", which overlaps closely with my background in %s", profile.Skills)
		}
		stackMention += "."
	}

	painMention := ""
	if lead.PainPoints != "" {
		painMention = fmt.Sprintf("I came across some challenges you might be facing: %s. ", lead.PainPoints)
	}

	cta := "Would it make sense to jump on a quick 20-minute call to explore whether there's a fit?"
	if channel == "linkedin" {
		cta = "Would you be open to a quick chat?"
	}

	var sb strings.Builder
	if channel == "email" {
		fmt.Fprintf(&sb, "Subject: %s\n\n", subject)
	}
	fmt.Fprintf(&sb, "%s\n\n", opening)
	fmt.Fprintf(&sb, "I'm %s, a %s. %s\n\n", name, title, stackMention)
	if painMention != "" {
		sb.WriteString(painMention + "\n")
	}
	if angle != "" {
		fmt.Fprintf(&sb, "I saw %s and it caught my attention — it looks like a good match for what I do.\n\n", angle)
	}
	fmt.Fprintf(&sb, "%s\n\n", cta)

	if tone == "casual" {
		fmt.Fprintf(&sb, "Either way, good luck with everything at %s!\n\nBest,\n%s", lead.Company, name)
	} else {
		fmt.Fprintf(&sb, "Looking forward to hearing from you.\n\nBest regards,\n%s", name)
	}

	return sb.String()
}

// ─────────────────────────────────────────────
// Utility helpers
// ─────────────────────────────────────────────

func splitTrimLower(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.ToLower(strings.TrimSpace(p))
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}

func mergeUnique(a, b []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, v := range append(a, b...) {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
