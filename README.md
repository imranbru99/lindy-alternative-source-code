# Understudy: open source Lindy alternative in Go

**Helpers for the work that repeats.** Understudy is a self-hosted platform for AI helpers. They read incoming messages, draft the answer, create tasks and contacts, follow up and report. Nothing goes out without your approval until you decide otherwise.

![Desk with drafts that wait for approval](docs/screenshots/desk.jpg)

## What it does

- **Desk with approvals.** Every draft lies next to the message it answers. Send it, change the words or decline. New drafts appear without reloading, and text you are editing is kept.
- **Helpers with one job each.** Instructions in plain words, a filter for certain words, and a list of what the helper may do. Six ready-made helpers to start from.
- **Web form and address per helper.** People write through a public form. Mail services and other systems post JSON or form data to a private address, which you can renew at any time.
- **Facts.** Write down prices, hours and rules once. Helpers use the ones that fit the question.
- **Follow-ups.** No answer after the days you set? The helper writes once more. It stops as soon as the person replies.
- **Reports on schedule.** Open tasks, waiting drafts and unanswered conversations at a set time, every day, on weekdays or on Mondays.
- **Tasks and contacts.** Helpers create them, your team works with them.
- **Calls to another system.** A helper can post to one address you set, with your approval or alone.
- **Work log.** Each run shows what came in, what was done, what was asked and who approved it. Failed runs can be started again.

## Built-in limits for safety

- A helper can answer only the person who wrote, never an address found in a message.
- It can use only the actions you switched on, whatever the model asks for.
- When a person writes again, the old draft is withdrawn. A draft can be sent only once, even if two people press the button together.
- After five answers to one conversation in 24 hours, the next one waits for a person. No-reply addresses get no answer.
- Forms and addresses have rate limits, and the form has a trap for robots.

## Screenshots

| | |
| --- | --- |
| ![Helper with instructions and permissions](docs/screenshots/helper.jpg) | ![Work log of one run](docs/screenshots/log.jpg) |
| ![Ready-made helpers](docs/screenshots/recipes.jpg) | ![Conversation](docs/screenshots/thread.jpg) |
| ![Public home page](docs/screenshots/home.jpg) | <img src="docs/screenshots/mobile.jpg" alt="Desk on a phone" width="300"> |

## Example

```bash
curl -X POST http://127.0.0.1:8080/in/ADDRESS_OF_THE_HELPER \
  -H "Content-Type: application/json" \
  -d '{"from": "Ada Obi <ada@example.com>", "subject": "Table", "text": "What does the delivery cost?"}'
```

The address is on the page of the helper. A few seconds later the draft is on your desk, or at `GET /api/v1/approvals` for other systems.

## Business features in every workspace

| Area | What is included |
| --- | --- |
| Public site | Home, features, pricing, about, FAQ, blog, contact, status, API docs, terms, privacy, sitemap |
| Accounts | Sign-up, sign-in, password reset, device list, rate limits |
| Teams | Several workspaces per user, email invitations, seat limits |
| Billing | Plans with enforced limits, invoices, manual payment approval, Stripe Checkout with signed webhooks |
| Support | Ticket threads between customers and staff |
| API | REST API, scoped keys (read-only or read and write), 120 requests a minute per key |
| Data | Search, filters and CSV export in every module |
| Administration | Users, workspaces, invoices, support desk, messages, blog, email log, audit log, settings |
| Live updates | Notifications over server-sent events |

## Roles

| Role | Access |
| --- | --- |
| Owner | Everything in the workspace, including plan and payments |
| Manager | Team, API keys, addresses of the helpers, model connection, activity log, all modules |
| Editor | Set up helpers, approve or decline drafts, answer people, all records |
| Viewer | Read and export, no approvals |
| Support (platform) | Users and workspaces (read), tickets, contact messages |
| Administrator (platform) | The whole installation |

## Quick start

You need Go 1.27 or newer, or Docker.

```bash
git clone https://github.com/imranbru99/lindy-alternative-source-code.git
cd lindy-alternative-source-code
go run . -demo
```

Open http://127.0.0.1:8080 and sign in with `owner@demo.test` and `demo-pass-2026`. The same password works for `admin@`, `support@`, `manager@`, `editor@` and `viewer@demo.test`. The `-demo` flag is for local testing only.

### Production

```bash
cp .env.example .env
# set BASE_URL, ADMIN_EMAIL and ADMIN_PASSWORD in .env
docker compose up -d --build
```

Put a reverse proxy with HTTPS in front of port 8080 and set `TRUST_PROXY=true` in `.env`, so that limits count each visitor and not the proxy. The proxy has to add the visitor's address to `X-Forwarded-For`, and port 8080 should be reachable only through it. Back up the `data` volume: it holds the database and the encryption key.

## Connecting a language model

Any endpoint that follows the OpenAI chat format with tool calls works, for example OpenAI, OpenRouter, Groq, vLLM, LM Studio or Ollama. The model gets the instructions of the helper, the conversation, the facts that fit and only the actions you allowed. Without a model, helpers use the answer template you wrote, and all other functions keep working.

Set it for the whole server with `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`, or per workspace under **Settings**. Keys are stored encrypted with AES-GCM.

To let workspaces use a model on a private address, set `ALLOW_PRIVATE_NETWORK=true`. It is off by default so that users cannot reach your internal network.

## Technology

- Go with the standard library HTTP server, router and templates
- SQLite in WAL mode through a pure Go driver, so there is no CGO and no separate database
- Server-rendered pages with a small amount of plain JavaScript, no front-end build step
- One binary with every template and asset embedded
- PBKDF2 password hashing, cross-origin request protection, content security policy, private-address blocking for outgoing requests

```
main.go              start-up and shutdown
internal/platform    accounts, roles, billing, support, administration, module engine
internal/agent       model client and network safety
internal/app         product modules
web                  templates, styles, scripts
```

Run the checks with `go vet ./... && go test ./...`.

## Known limits

- Understudy does not read a mailbox. Messages arrive through the web form of a helper or its address, for example from the forwarding feature of your mail provider.
- Without a mail server in `.env`, approved answers are stored in the email log of the administrator and not delivered.
- There are no ready connections to calendars, CRM systems, chat apps or phones. A helper can call one address that you set.
- Without a model, helpers choose facts by matching English words. A question in other words can miss a fact, so read the draft.
- Text from outside can influence a language model. Keep "ask first" on for anything that matters.
- The model connection was tested with a stand-in server, not with a commercial provider.
- One server process per database. SQLite suits small and medium teams, not multi-server clusters.
- Paid plans last one month and are renewed by a new payment. There is no automatic card renewal.
- The Docker files are provided as a starting point and were not run in the release checks.
- Stripe and email need your own accounts and keys. Test them with your credentials before launch.
- The terms and privacy pages are templates and need legal review.

## License

[MIT](LICENSE)

## Notice

Understudy is an independent project. It is not affiliated with, endorsed by or connected to Lindy, and it contains no code or assets from Lindy. The name Lindy belongs to its owner and is used here only to describe the kind of product.

## Contact

Built and maintained by **Imran Ahmed**. For custom development, installation, integrations or a tailored version of this project:

- Contact: https://imrandev.bd/contact
- Website: https://imrandev.bd
- GitHub: https://github.com/imranbru99
