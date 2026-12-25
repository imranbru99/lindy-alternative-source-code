// Package app contains the product modules.
package app

import "github.com/imranbru99/lindy-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Understudy", Tagline: "Helpers for the work that repeats",
	Description: "Understudy is a self-hosted platform for AI helpers. They read incoming messages, draft answers, create tasks and contacts, follow up and report. Nothing leaves without your approval until you decide otherwise.",
	Repo:        "https://github.com/imranbru99/lindy-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "mail", Title: "Answers incoming messages", Text: "Each helper has its own web form and address for other systems. It reads the message, finds the right facts and drafts an answer."},
		{Icon: "check", Title: "Approval first", Text: "Drafts wait on your desk. Send them, change the words or decline. Give a helper more freedom when you trust it."},
		{Icon: "clock", Title: "Follows up", Text: "No answer after a few days? The helper writes once more, and stops as soon as the person replies."},
		{Icon: "users", Title: "Keeps contacts and tasks", Text: "New people are saved once, and work for your team becomes a task with a date."},
		{Icon: "chart", Title: "Reports on time", Text: "Start the day with open tasks, waiting drafts and unanswered conversations, at the hour you choose."},
		{Icon: "list", Title: "Every step on record", Text: "See what a helper read, what it did, what it asked for and who approved it."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need a language model?", A: "For answers written to fit each message, yes. Connect any endpoint that follows the OpenAI format. Without one, helpers use your answer template, match your facts by words, and still create tasks, contacts, follow-ups and reports."},
		{Q: "How do messages get in?", A: "Through the web form of a helper or its address for other systems. Most mail providers and form tools can forward messages to such an address."},
		{Q: "Can a message trick a helper?", A: "Text can influence a language model. That is why a helper can only answer the person who wrote, can only call the one address you set, and asks you first by default."},
		{Q: "Does it read my mailbox?", A: "No. It handles only what you forward to it. Answers are sent through your own mail server."},
		{Q: "Is Understudy the same as Lindy?", A: "No. It is an independent project with its own code and has no connection to Lindy."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Solo", Blurb: "To hand over the first job.", Limits: map[string]int64{"runs": 100, "seats": 2, "helpers": 3}, Perks: []string{"100 runs a month", "3 helpers", "2 seats"}},
		{Key: "team", Name: "Company", Blurb: "For teams with a shared desk.", Price: 3900, Limits: map[string]int64{"runs": 5000, "seats": 15, "helpers": 25}, Perks: []string{"5,000 runs a month", "25 helpers", "15 seats"}},
		{Key: "org", Name: "Ensemble", Blurb: "For many teams and clients.", Price: 19900, Limits: map[string]int64{"runs": -1, "seats": -1, "helpers": -1}, Perks: []string{"Unlimited runs", "Unlimited helpers", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/helpers", Label: "Helpers", Icon: "users", Min: "viewer"}, {Href: "/app/conversations", Label: "Conversations", Icon: "chat", Min: "viewer"}, {Href: "/app/tasks", Label: "Tasks", Icon: "check", Min: "viewer"}, {Href: "/app/people", Label: "Contacts", Icon: "book", Min: "viewer"}, {Href: "/app/facts", Label: "Facts", Icon: "brain", Min: "viewer"}, {Href: "/app/log", Label: "Work log", Icon: "list", Min: "viewer"},
	},
	Metrics: map[string]string{"runs": "runs"},
	Post: platform.Post{Title: "The same twenty questions", Summary: "Write your answers once, on a calm day.",
		Body: "Look through the messages of the last month and count. In most small companies a handful of questions makes up most of the post: price, delivery, opening hours, changes to an order.\n\nWrite one good answer for each, with the facts in it and in the tone you would use at the counter. Let somebody who does not work with you read them. Whatever they ask next belongs into the answer.\n\nThen let Understudy draft with those facts, and read each draft before it goes out. When you have changed nothing for a month, you can think about giving a step away."},
	About:     []string{"An understudy learns the part and steps in when needed. The lead still belongs to you.", "We build for small companies where the same twenty questions arrive every week and nobody has time to answer them well."},
	DocsIntro: "Send messages to your helpers, read their runs and approve their drafts from other systems.",
}
