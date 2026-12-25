package app

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/lindy-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

const schema = `
CREATE TABLE IF NOT EXISTS threads(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, helper_id INTEGER NOT NULL REFERENCES helpers(id) ON DELETE CASCADE, name TEXT NOT NULL, email TEXT NOT NULL, subject TEXT NOT NULL, topic TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', follow_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_threads ON threads(workspace_id,updated_at);
CREATE INDEX IF NOT EXISTS ix_threads_who ON threads(helper_id,email,topic);
CREATE TABLE IF NOT EXISTS letters(id INTEGER PRIMARY KEY AUTOINCREMENT, thread_id INTEGER NOT NULL REFERENCES threads(id) ON DELETE CASCADE, dir TEXT NOT NULL, author TEXT NOT NULL, text TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_letters ON letters(thread_id,id);
CREATE TABLE IF NOT EXISTS runs(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, helper_id INTEGER NOT NULL REFERENCES helpers(id) ON DELETE CASCADE, thread_id INTEGER REFERENCES threads(id) ON DELETE CASCADE, cause TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'queued', engine TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, done_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_runs ON runs(workspace_id,id);
CREATE INDEX IF NOT EXISTS ix_runs_wait ON runs(id) WHERE status='queued';
CREATE TABLE IF NOT EXISTS steps(id INTEGER PRIMARY KEY AUTOINCREMENT, run_id INTEGER NOT NULL REFERENCES runs(id) ON DELETE CASCADE, workspace_id INTEGER NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, text TEXT NOT NULL DEFAULT '', status TEXT NOT NULL, by_user INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, done_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_steps ON steps(run_id,id);
CREATE INDEX IF NOT EXISTS ix_steps_wait ON steps(workspace_id,id) WHERE status='waiting';
CREATE UNIQUE INDEX IF NOT EXISTS ix_helper_token ON helpers(token) WHERE token<>'';
`

type service struct {
	a     *platform.App
	quota sync.Mutex // guards the check and count of a run
}

// Setup registers modules, pages and the background worker.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a: a}
	for _, m := range s.modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	// work that was cut off by a restart is not repeated on its own, because it may have sent something
	if _, err := a.DB.Exec("UPDATE runs SET status='failed',note='Interrupted by a restart. Run it again if nothing was sent.' WHERE status='running'"); err != nil {
		return err
	}
	s.routes()
	a.Dashboard = s.desk
	a.Starter = s.starter
	for range 4 {
		a.Every(bg, time.Second, s.work)
	}
	a.Every(bg, 10*time.Second, func(context.Context) { s.clock(time.Now()) })
	return nil
}

var clockTime = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (s *service) modules() []*platform.Resource {
	return []*platform.Resource{
		{Key: "helpers", Title: "Helpers", Singular: "helper", Limit: "helpers", Order: "name", Desc: "Each helper has one job, its own instructions and its own limits.", Show: s.helper, Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "job", Label: "Job in one sentence", Type: "text", List: true},
			{Name: "starts", Label: "Starts with", Type: "select", Options: []string{"message", "schedule"}, Default: "message", List: true, Help: "A message that comes in, or a time of day."},
			{Name: "instructions", Label: "Instructions", Type: "textarea", Required: true, Help: "How to answer, what to ask for, what to leave to a person."},
			{Name: "only_if", Label: "Only messages with these words", Type: "text", Help: "Separate words with commas. Empty means every message."},
			{Name: "reply", Label: "Answer without a language model", Type: "textarea", Help: "Use {name}, {subject} and {facts}. {facts} is replaced by the best matching facts."},
			{Name: "may_reply", Label: "May answer the person who wrote", Type: "bool"},
			{Name: "may_task", Label: "May create tasks", Type: "bool"},
			{Name: "may_contact", Label: "May save contacts", Type: "bool"},
			{Name: "hook", Label: "May call this address", Type: "url", Min: "editor", Help: "Optional. Receives the message and a summary as JSON."},
			{Name: "approval", Label: "Approval", Type: "select", Options: []string{"ask_first", "act_alone"}, Default: "ask_first", List: true, Help: "Ask first: answers and calls wait on the desk."},
			{Name: "follow_days", Label: "Follow up after days without an answer", Type: "number", Default: "0", Help: "0 means never."},
			{Name: "follow_text", Label: "Follow-up text", Type: "textarea", Help: "Use {name} and {subject}."},
			{Name: "at", Label: "Time for scheduled helpers", Type: "text", Default: "08:00", Help: "Hours and minutes, in the time zone of the person who created it."},
			{Name: "days", Label: "Days", Type: "select", Options: []string{"every_day", "weekdays", "mondays"}, Default: "weekdays"},
			{Name: "status", Label: "Status", Type: "select", Options: []string{"active", "paused"}, Default: "active", List: true},
			{Name: "token", Label: "Token", Type: "text", Internal: true, Min: "manager"},
			{Name: "last_day", Label: "Last report", Type: "text", Internal: true},
		}, Check: func(_ *ctx, r Row) error {
			if _, set := r["at"]; set && r.S("starts") == "schedule" && !clockTime.MatchString(r.S("at")) {
				return platform.UserError("Write the time like 08:00.")
			}
			if n := r.I("follow_days"); n < 0 || n > 60 {
				return platform.UserError("Follow up after 0 to 60 days.")
			}
			return nil
		}, Saved: func(_ *ctx, id int64, _ bool) {
			_, _ = s.a.DB.Run("UPDATE helpers SET token=? WHERE id=? AND token=''", platform.Token(18), id)
		}},
		{Key: "tasks", Title: "Tasks", Singular: "task", Order: "status DESC,due,id DESC", Desc: "Work for people, created by you or by helpers.", Fields: []platform.Field{
			{Name: "title", Label: "Task", Type: "text", Required: true, List: true},
			{Name: "details", Label: "Details", Type: "textarea"},
			{Name: "due", Label: "Due", Type: "date", List: true},
			{Name: "status", Label: "Status", Type: "select", Options: []string{"open", "done"}, Default: "open", List: true},
			{Name: "source", Label: "Created by", Type: "text", Internal: true, List: true},
		}, Actions: []platform.Action{{Name: "done", Label: "Mark as done", Min: "editor", Do: func(_ *ctx, r Row) (string, error) {
			_, err := s.a.DB.Run("UPDATE tasks SET status='done' WHERE id=?", r.I("id"))
			return "Done.", err
		}}}},
		{Key: "people", Title: "Contacts", Singular: "contact", Desc: "People who wrote to your helpers, and those you add.", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "email", Label: "Email", Type: "text", List: true},
			{Name: "company", Label: "Company", Type: "text", List: true},
			{Name: "stage", Label: "Stage", Type: "select", Options: []string{"new", "talking", "client", "closed"}, Default: "new", List: true},
			{Name: "notes", Label: "Notes", Type: "textarea"},
		}},
		{Key: "facts", Title: "Facts", Singular: "fact", Order: "name", Desc: "What helpers may say about your business. They use only the facts that fit a message.", Fields: []platform.Field{
			{Name: "name", Label: "Question or topic", Type: "text", Required: true, List: true},
			{Name: "text", Label: "Answer", Type: "textarea", Required: true, List: true},
		}},
	}
}

// Recipes are ready-made helpers.
var Recipes = []Row{
	{"key": "support", "name": "First answer", "job": "Answers common questions and leaves the rest to a person", "starts": "message", "instructions": "Answer questions with the facts you are given. If they do not cover the question, say that a colleague will reply within one working day and create a task with the open question. Never promise refunds, dates or prices that are not in the facts.", "reply": "Hello {name},\n\nthank you for your message about “{subject}”.\n\n{facts}\n\nIf this does not answer your question, simply reply and a colleague will take over.\n\nKind regards", "may_reply": 1, "may_task": 1, "may_contact": 1},
	{"key": "leads", "name": "New enquiries", "job": "Welcomes possible clients and asks what is missing", "starts": "message", "instructions": "Thank the person and ask for what is missing: what they need, by when, and their budget. Ask at most three questions. Save the contact. Create a task to call them when they name a date or a budget.", "reply": "Hello {name},\n\nthank you for your enquiry. To prepare a good answer, I have three short questions:\n\n1. What should the result look like?\n2. When do you need it?\n3. What budget do you have in mind?\n\n{facts}\n\nKind regards", "may_reply": 1, "may_task": 1, "may_contact": 1, "follow_days": 4, "follow_text": "Hello {name},\n\ndo you still need help with “{subject}”? A short answer to my questions is enough. If it is no longer relevant, you do not have to do anything.\n\nKind regards"},
	{"key": "visits", "name": "Appointments", "job": "Collects dates and passes them on", "starts": "message", "instructions": "The person wants an appointment. Ask for two possible times if none are named. If times are named, say that a colleague confirms one of them, and create a task with the times. Never confirm a time yourself.", "reply": "Hello {name},\n\nthank you. Please send me two times that suit you, and a colleague will confirm one of them.\n\n{facts}\n\nKind regards", "may_reply": 1, "may_task": 1, "may_contact": 1},
	{"key": "morning", "name": "Morning report", "job": "Lists what is open before the day starts", "starts": "schedule", "at": "08:00", "days": "weekdays", "instructions": "Write a short report: what waits for approval, which tasks are due or late, and which conversations have no answer. Name the most urgent item first. No greetings."},
	{"key": "sorter", "name": "Message sorter", "job": "Turns every message into a task, without answering", "starts": "message", "instructions": "Create one task that says who wants what, by when. Do not answer the person.", "may_task": 1, "may_contact": 1},
	{"key": "bridge", "name": "Bridge to another system", "job": "Passes urgent messages to an address you set", "starts": "message", "only_if": "urgent, broken, outage, emergency", "instructions": "If the message describes something that is broken now, call the address with a summary of one sentence. Otherwise create a task.", "may_task": 1},
}

func (s *service) hire(ws, owner int64, key, status string) (int64, error) {
	for _, r := range Recipes {
		if r.S("key") != key {
			continue
		}
		x := Row{"workspace_id": ws, "created_by": owner, "created_at": platform.Now(), "approval": "ask_first", "status": status, "token": platform.Token(18), "at": "08:00", "days": "weekdays"}
		for k, v := range r {
			if k != "key" {
				x[k] = v
			}
		}
		return s.a.DB.Insert("helpers", x)
	}
	return 0, platform.ErrNotFound
}

func (s *service) starter(ws, owner int64) error {
	for _, k := range []string{"support", "morning"} {
		if _, err := s.hire(ws, owner, k, "active"); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) zone(uid int64) *time.Location {
	u, _ := s.a.DB.One("SELECT timezone FROM users WHERE id=?", uid)
	if l, err := time.LoadLocation(u.S("timezone")); err == nil {
		return l
	}
	return time.UTC
}

// Seed adds sample records for the demo.
func Seed(a *platform.App, ws, owner int64) error {
	s, now := &service{a: a}, platform.Now()
	ids := map[string]int64{}
	for _, k := range []string{"support", "leads", "morning"} {
		id, err := s.hire(ws, owner, k, "active")
		if err != nil {
			return err
		}
		ids[k] = id
	}
	add := func(table string, r Row) error {
		r["workspace_id"], r["created_by"], r["created_at"] = ws, owner, now
		_, err := a.DB.Insert(table, r)
		return err
	}
	for _, f := range [][2]string{{"Delivery time", "Furniture made to order takes six to eight weeks. Repairs take about ten days."}, {"Delivery cost and area", "We deliver within 60 kilometres of the workshop. Delivery costs 45 euros and is free for orders above 900 euros."}, {"Opening hours", "The workshop is open Tuesday to Friday from 10:00 to 18:00 and Saturday from 10:00 to 14:00."}, {"Wood and care", "We work with oak, ash and walnut. Oil the surface twice a year with a cloth. Never use steam."}, {"Repairs and warranty", "Every new piece has a warranty of five years. Send a photo of the damage and we tell you what the repair costs."}} {
		if err := add("facts", Row{"name": f[0], "text": f[1]}); err != nil {
			return err
		}
	}
	for _, t := range []Row{{"title": "Send wood samples to Noor Hassan", "due": time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02"), "status": "open", "source": "You"}, {"title": "Confirm the workshop visit of the school class", "due": time.Now().UTC().AddDate(0, 0, 3).Format("2006-01-02"), "status": "open", "source": "First answer"}} {
		if err := add("tasks", t); err != nil {
			return err
		}
	}
	h := func(k string) Row { r, _ := a.DB.One("SELECT * FROM helpers WHERE id=?", ids[k]); return r }
	for _, m := range [][5]string{
		{"leads", "Tomasz Zielinski", "tomasz@example.com", "Eight chairs for a café", "Hello, we are opening a small café in March and need eight sturdy chairs, ash if possible. Our budget is about 2,400 euros. Can you do that?"},
		{"support", "Noor Hassan", "noor@example.com", "Table and delivery", "Hi! How long does an oak table take, and what does the delivery cost? I live 40 kilometres away."},
		{"support", "Elena Marchetti", "elena@example.com", "Scratch on the sideboard", "Good morning, our sideboard has a deep scratch after moving house. Is this covered by the warranty or do you do repairs?"},
	} {
		if _, err := s.receive(h(m[0]), m[1], m[2], m[3], m[4]); err != nil {
			return err
		}
	}
	for s.next(context.Background()) {
	}
	// one conversation that is already finished
	st, err := a.DB.One("SELECT * FROM steps WHERE workspace_id=? AND kind='reply' AND status='waiting' ORDER BY id DESC LIMIT 1", ws)
	if err != nil {
		return err
	}
	return s.decide(st, owner, true, "")
}

// norm makes subjects comparable: “Re: Re: Table ” and “table” are one topic.
func norm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for {
		t := s
		for _, p := range []string{"re:", "aw:", "fw:", "fwd:", "wg:", "sv:"} {
			t = strings.TrimSpace(strings.TrimPrefix(t, p))
		}
		if t == s {
			return s
		}
		s = t
	}
}
