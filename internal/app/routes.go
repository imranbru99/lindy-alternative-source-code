package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/imranbru99/lindy-alternative-source-code/internal/platform"
)

const stepList = "SELECT s.*,r.helper_id,r.thread_id,r.cause,h.name AS helper,t.name AS person,t.email,t.subject,u.name AS decided,(SELECT text FROM letters p WHERE p.thread_id=t.id AND p.dir='in' ORDER BY p.id DESC LIMIT 1) AS message FROM steps s JOIN runs r ON r.id=s.run_id JOIN helpers h ON h.id=r.helper_id LEFT JOIN threads t ON t.id=r.thread_id LEFT JOIN users u ON u.id=s.by_user "

func (s *service) desk(c *ctx) (string, Row, error) {
	db, ws := s.a.DB, c.WSID()
	w, err := db.All(stepList+"WHERE s.workspace_id=? AND s.status='waiting' ORDER BY s.id LIMIT 30", ws)
	if err != nil {
		return "", nil, err
	}
	d := Row{"Title": "Desk", "Waiting": w}
	d["Helpers"], _ = db.All("SELECT h.id,h.name,h.job,h.status,h.starts,h.at,(SELECT COUNT(*) FROM runs r WHERE r.helper_id=h.id AND r.created_at>?) AS n FROM helpers h WHERE h.workspace_id=? ORDER BY h.status,h.name LIMIT 12", platform.Now()-7*86400, ws)
	d["Recent"], _ = db.All(stepList+"WHERE s.workspace_id=? AND s.status IN('done','declined','failed') AND s.kind<>'note' ORDER BY s.done_at DESC,s.id DESC LIMIT 8", ws)
	return "dash", d, nil
}

func (s *service) helper(c *ctx, h Row) error {
	rs, err := s.runs(c, "r.helper_id=?", h.I("id"), 10)
	if err != nil {
		return err
	}
	return c.Render("helper", Row{"Title": h.S("name"), "H": h, "Runs": rs, "Base": s.a.Cfg.BaseURL, "Model": s.model(c.WS).Ready()})
}

func (s *service) runs(c *ctx, where string, arg any, n int) ([]Row, error) {
	return s.a.DB.All("SELECT r.*,h.name AS helper,t.name AS person,t.subject FROM runs r JOIN helpers h ON h.id=r.helper_id LEFT JOIN threads t ON t.id=r.thread_id WHERE r.workspace_id=? AND "+where+" ORDER BY r.id DESC LIMIT ?", c.WSID(), arg, n)
}

// byToken finds an active helper that takes messages.
func (s *service) byToken(t string) (Row, error) {
	h, err := s.a.DB.One("SELECT h.*,w.name AS company FROM helpers h JOIN workspaces w ON w.id=h.workspace_id WHERE h.token=? AND h.token<>'' AND h.starts='message' AND h.status='active' AND w.status='active'", t)
	if err == nil && h == nil {
		err = platform.ErrNotFound
	}
	return h, err
}

// parse accepts the field names that mail and form services commonly use.
func parse(get func(string) string) (name, email, subject, text string, err error) {
	first := func(ks ...string) string {
		for _, k := range ks {
			if v := strings.TrimSpace(get(k)); v != "" {
				return v
			}
		}
		return ""
	}
	a, e := mail.ParseAddress(first("email", "from", "From", "sender"))
	if e != nil {
		return "", "", "", "", platform.UserError("A valid email address is needed.")
	}
	name = first("name")
	if name == "" {
		name = a.Name
	}
	text = first("text", "message", "stripped-text", "body-plain", "TextBody", "body")
	if text == "" || len(text) > 20000 {
		return "", "", "", "", platform.UserError("A message of up to 20,000 characters is needed.")
	}
	return name, a.Address, first("subject", "Subject"), text, nil
}

func (s *service) routes() {
	a := s.a
	a.Public("GET /write/{token}", func(c *ctx) error {
		h, err := s.byToken(c.R.PathValue("token"))
		if err != nil {
			return err
		}
		c.W.Header().Set("X-Robots-Tag", "noindex")
		return c.Render("write", Row{"Title": "Write to " + h.S("company"), "H": h, "Sent": c.F("sent") != ""})
	})
	a.Public("POST /write/{token}", func(c *ctx) error {
		h, err := s.byToken(c.R.PathValue("token"))
		if err != nil {
			return err
		}
		to := "/write/" + h.S("token")
		if c.F("website") != "" { // filled only by robots
			return c.Go(to+"?sent=1", "")
		}
		if !a.Allow("write:"+c.IP(), 10, 10*time.Minute) || !a.Allow("in:"+h.S("id"), 600, time.Hour) {
			return c.Fail(to, "Too many messages. Try again later.")
		}
		n, e, sub, t, err := parse(c.F)
		if err != nil {
			return c.Fail(to, err.Error())
		}
		if _, err := s.receive(h, n, e, sub, t); err != nil {
			return err
		}
		return c.Go(to+"?sent=1", "")
	})
	a.Public("POST /in/{token}", func(c *ctx) error {
		h, err := s.byToken(c.R.PathValue("token"))
		if err != nil {
			if errors.Is(err, platform.ErrNotFound) {
				return c.JSON(404, Row{"error": "No active helper has this address."})
			}
			return err
		}
		if !a.Allow("in:"+h.S("id"), 600, time.Hour) {
			return c.JSON(429, Row{"error": "Too many messages."})
		}
		get := c.F
		if strings.Contains(c.R.Header.Get("Content-Type"), "json") {
			m := map[string]any{}
			if json.NewDecoder(c.R.Body).Decode(&m) != nil {
				return c.JSON(422, Row{"error": "The JSON could not be read."})
			}
			get = func(k string) string { v, _ := m[k].(string); return v }
		}
		n, e, sub, t, err := parse(get)
		if err != nil {
			return c.JSON(422, Row{"error": err.Error()})
		}
		id, err := s.receive(h, n, e, sub, t)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusAccepted, Row{"conversation": id})
	})
	a.Member("GET /app/recipes", "editor", func(c *ctx) error { return c.Render("recipes", Row{"Title": "Ready-made helpers", "Recipes": Recipes}) })
	a.Member("POST /app/recipes/{key}", "editor", func(c *ctx) error {
		if lim, ok := a.PlanOf(c.WS).Limits["helpers"]; ok && lim >= 0 && a.DB.Int("SELECT COUNT(*) FROM helpers WHERE workspace_id=?", c.WSID()) >= lim {
			return platform.UserError("Your plan has no room for another helper. Upgrade to add more.")
		}
		id, err := s.hire(c.WSID(), c.UID(), c.R.PathValue("key"), "paused")
		if err != nil {
			return err
		}
		c.Audit("helpers.create", c.R.PathValue("key"))
		return c.Go("/app/helpers/"+Row{"id": id}.S("id")+"/edit", "Added and still paused. Adjust it, then set it to active.")
	})
	a.Member("POST /app/helpers/{id}/try", "editor", func(c *ctx) error {
		h, err := a.Record("helpers", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		if h.S("starts") == "schedule" {
			if err := s.queue(h, 0, "by_hand"); err != nil {
				return err
			}
		} else if c.F("text") == "" {
			return platform.UserError("Write a message first.")
		} else if _, err := s.receive(h, c.User.S("name"), c.User.S("email"), c.F("subject"), c.F("text")); err != nil {
			return err
		}
		id := a.DB.Int("SELECT COALESCE(MAX(id),0) FROM runs WHERE helper_id=?", h.I("id"))
		return c.Go("/app/log/"+Row{"id": id}.S("id"), "")
	})
	a.Member("POST /app/helpers/{id}/renew", "manager", func(c *ctx) error {
		h, err := a.Record("helpers", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		if _, err := a.DB.Run("UPDATE helpers SET token=? WHERE id=?", platform.Token(18), h.I("id")); err != nil {
			return err
		}
		c.Audit("helpers.renew", h.S("name"))
		return c.Go("/app/helpers/"+h.S("id"), "New addresses are ready. The old ones no longer work.")
	})
	a.Member("GET /app/log", "viewer", func(c *ctx) error {
		st := c.F("status")
		rs, err := s.runs(c, "(?2='' OR r.status=?2)", st, 200)
		if err != nil {
			return err
		}
		return c.Render("runs", Row{"Title": "Work log", "Rows": rs, "Status": st, "All": []string{"waiting", "done", "failed", "queued"}})
	})
	a.Member("GET /app/log/{id}", "viewer", func(c *ctx) error {
		rs, err := s.runs(c, "r.id=?", c.ID("id"), 1)
		if err != nil {
			return err
		}
		if len(rs) == 0 {
			return platform.ErrNotFound
		}
		st, err := a.DB.All(stepList+"WHERE s.run_id=? ORDER BY s.id", c.ID("id"))
		if err != nil {
			return err
		}
		return c.Render("run", Row{"Title": rs[0].S("helper"), "R": rs[0], "Steps": st})
	})
	a.Member("POST /app/log/{id}/again", "editor", func(c *ctx) error {
		n, err := a.DB.Changed("UPDATE runs SET status='queued',note='' WHERE id=? AND workspace_id=? AND status='failed'", c.ID("id"), c.WSID())
		if err != nil {
			return err
		}
		if n == 0 {
			return platform.ErrNotFound
		}
		if err := a.CheckQuota(c.WSID(), "runs"); err != nil {
			_, _ = a.DB.Run("UPDATE runs SET status='failed',note=? WHERE id=?", err.Error(), c.ID("id"))
			return err
		}
		return c.Go("/app/log/"+c.R.PathValue("id"), "Started again.")
	})
	step := func(c *ctx) (Row, error) { return a.Record("steps", c.WSID(), c.ID("id")) }
	a.Member("POST /app/steps/{id}", "editor", func(c *ctx) error {
		st, err := step(c)
		if err != nil {
			return err
		}
		yes, to := c.F("no") == "", "/app"
		if c.F("back") == "run" {
			to = "/app/log/" + st.S("run_id")
		}
		if err := s.decide(st, c.UID(), yes, c.F("text")); err != nil {
			return err
		}
		c.Audit("steps."+map[bool]string{true: "approve", false: "decline"}[yes], st.S("title"))
		if !yes {
			return c.Go(to, "Declined. Nothing was sent.")
		}
		if st.S("kind") == "reply" && a.Cfg.SMTPHost == "" {
			return c.Go(to, "Approved. No mail server is set up, so the answer is only stored in the email log.")
		}
		return c.Go(to, "Approved and sent.")
	})
	a.Member("GET /app/conversations", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT t.*,h.name AS helper,(SELECT text FROM letters p WHERE p.thread_id=t.id ORDER BY p.id DESC LIMIT 1) AS last FROM threads t JOIN helpers h ON h.id=t.helper_id WHERE t.workspace_id=?1 AND (?2='' OR t.status=?2) AND (?3='' OR t.name LIKE '%'||?3||'%' OR t.email LIKE '%'||?3||'%' OR t.subject LIKE '%'||?3||'%') ORDER BY t.updated_at DESC,t.id DESC LIMIT 200", c.WSID(), c.F("status"), c.F("q"))
		if err != nil {
			return err
		}
		return c.Render("threads", Row{"Title": "Conversations", "Rows": rs, "Q": c.F("q"), "Status": c.F("status"), "All": []string{"open", "answered", "closed"}})
	})
	a.Member("GET /app/conversations/{id}", "viewer", func(c *ctx) error {
		t, err := a.Record("threads", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		ps, err := a.DB.All("SELECT * FROM letters WHERE thread_id=? ORDER BY id", t.I("id"))
		if err != nil {
			return err
		}
		w, err := a.DB.All(stepList+"WHERE r.thread_id=? AND s.status='waiting' ORDER BY s.id", t.I("id"))
		if err != nil {
			return err
		}
		h, _ := a.DB.One("SELECT id,name FROM helpers WHERE id=?", t.I("helper_id"))
		return c.Render("thread", Row{"Title": t.S("subject"), "T": t, "Posts": ps, "Waiting": w, "H": h})
	})
	a.Member("POST /app/conversations/{id}", "editor", func(c *ctx) error {
		t, err := a.Record("threads", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		to := "/app/conversations/" + t.S("id")
		if c.F("close") != "" {
			if _, err := a.DB.Run("UPDATE threads SET status='closed',follow_at=0 WHERE id=?", t.I("id")); err != nil {
				return err
			}
			return c.Go(to, "Closed. A new message starts a new conversation.")
		}
		text := c.F("text")
		if text == "" || len(text) > 20000 {
			return platform.UserError("Write an answer first.")
		}
		a.MailPrivate(t.S("email"), "Re: "+t.S("subject"), text)
		if _, err := a.DB.Insert("letters", Row{"thread_id": t.I("id"), "dir": "out", "author": c.User.S("name"), "text": text, "created_at": platform.Now()}); err != nil {
			return err
		}
		if _, err := a.DB.Run("UPDATE threads SET status='answered',follow_at=0,updated_at=? WHERE id=?", platform.Now(), t.I("id")); err != nil {
			return err
		}
		return c.Go(to, "Answer stored and handed to the mail server, if one is set up.")
	})
	a.API("GET /api/v1/approvals", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT s.id,s.run_id,s.kind,s.title,s.text,s.created_at FROM steps s WHERE s.workspace_id=? AND s.status='waiting' ORDER BY s.id LIMIT 200", c.WSID())
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"data": rs})
	})
	a.API("POST /api/v1/approvals/{id}", "editor", func(c *ctx) error {
		var in struct {
			Approve *bool
			Text    string
		}
		if json.NewDecoder(c.R.Body).Decode(&in) != nil || in.Approve == nil {
			return platform.UserError("Send a JSON object with approve set to true or false.")
		}
		st, err := step(c)
		if err != nil {
			return err
		}
		if err := s.decide(st, c.UID(), *in.Approve, in.Text); err != nil {
			return err
		}
		return c.JSON(200, Row{"ok": true})
	})
	a.API("GET /api/v1/log/{id}", "viewer", func(c *ctx) error {
		r, err := a.Record("runs", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		st, err := a.DB.All("SELECT id,kind,title,text,status,created_at FROM steps WHERE run_id=? ORDER BY id", r.I("id"))
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"id": r["id"], "status": r["status"], "cause": r["cause"], "engine": r["engine"], "note": r["note"], "steps": st})
	})
}
