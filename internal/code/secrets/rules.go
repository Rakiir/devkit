package secrets

import "regexp"

// Rule recognizes one kind of secret.
type Rule struct {
	ID          string
	Description string
	re          *regexp.Regexp // group 1 is the secret
	// keywords must appear in the line (case-insensitive) for the rule to
	// run, which keeps scanning fast.
	keywords []string
	// show is how many leading characters of a match are a public prefix
	// (such as "ghp_") and may be printed; -1 prints the match, for the
	// private key header, which is not secret itself.
	show int
	// minEntropy, when set, rejects matches that look like words or
	// placeholders (Shannon entropy in bits per character).
	minEntropy float64
	// generic rules also reject common placeholder values.
	generic bool
}

// keywordName matches the shape of "name = 'value'" in most languages and
// config formats, for names that suggest a credential.
const keywordName = `(?i)[\w.-]*(?:password|passwd|pwd|secret|token|api[_-]?key|apikey|access[_-]?key|auth[_-]?key|private[_-]?key|client[_-]?secret|credentials?)[\w.-]*`

// Rules are the checks code secrets runs, most specific first.
var Rules = []Rule{
	{ID: "private-key", Description: "private key", re: regexp.MustCompile(`-----BEGIN ((?:RSA |DSA |EC |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?)-----`), keywords: []string{"private key"}, show: -1},
	{ID: "aws-access-key-id", Description: "AWS access key ID", re: regexp.MustCompile(`\b((?:AKIA|ASIA|ABIA|ACCA)[A-Z0-9]{16})\b`), keywords: []string{"akia", "asia", "abia", "acca"}, show: 4},
	{ID: "aws-secret-access-key", Description: "AWS secret access key", re: regexp.MustCompile(`(?i)aws.{0,20}?(?:secret|private).{0,20}?["'=:\s]+([A-Za-z0-9/+=]{40})(?:[^A-Za-z0-9/+=]|$)`), keywords: []string{"aws"}, minEntropy: 4},
	{ID: "github-token", Description: "GitHub token", re: regexp.MustCompile(`\b((?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36,255}|github_pat_[A-Za-z0-9_]{60,255})\b`), keywords: []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"}, show: 4},
	{ID: "gitlab-token", Description: "GitLab token", re: regexp.MustCompile(`\b(glpat-[A-Za-z0-9_-]{20,})\b`), keywords: []string{"glpat-"}, show: 6},
	{ID: "slack-token", Description: "Slack token", re: regexp.MustCompile(`\b(xox[abposr]-[A-Za-z0-9-]{10,})\b`), keywords: []string{"xox"}, show: 5},
	{ID: "slack-webhook", Description: "Slack webhook URL", re: regexp.MustCompile(`(https://hooks\.slack\.com/services/[A-Za-z0-9+/_-]{20,})`), keywords: []string{"hooks.slack.com"}, show: 33},
	{ID: "stripe-key", Description: "Stripe live key", re: regexp.MustCompile(`\b((?:sk|rk)_live_[A-Za-z0-9]{20,})\b`), keywords: []string{"_live_"}, show: 8},
	{ID: "google-api-key", Description: "Google API key", re: regexp.MustCompile(`\b(AIza[0-9A-Za-z_-]{35})(?:[^0-9A-Za-z_-]|$)`), keywords: []string{"aiza"}, show: 4},
	{ID: "anthropic-api-key", Description: "Anthropic API key", re: regexp.MustCompile(`\b(sk-ant-(?:api|admin)\d{2}-[A-Za-z0-9_-]{80,})`), keywords: []string{"sk-ant-"}, show: 7},
	{ID: "openai-api-key", Description: "OpenAI API key", re: regexp.MustCompile(`\b(sk-(?:proj-|svcacct-|admin-)?[A-Za-z0-9_-]{20,}T3BlbkFJ[A-Za-z0-9_-]{20,}|sk-(?:proj|svcacct|admin)-[A-Za-z0-9_-]{40,})`), keywords: []string{"sk-"}, show: 3},
	{ID: "npm-token", Description: "npm access token", re: regexp.MustCompile(`\b(npm_[A-Za-z0-9]{36})\b`), keywords: []string{"npm_"}, show: 4},
	{ID: "sendgrid-key", Description: "SendGrid API key", re: regexp.MustCompile(`\b(SG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43})\b`), keywords: []string{"sg."}, show: 3},
	{ID: "jwt", Description: "JSON Web Token", re: regexp.MustCompile(`\b(eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,})`), keywords: []string{"eyj"}, show: 3},
	{ID: "url-password", Description: "password in URL", re: regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s:/@'"]+:([^\s/@'"]{3,})@[^\s'"]+`), keywords: []string{"://"}, generic: true},
	{ID: "generic-secret", Description: "hard-coded credential", re: regexp.MustCompile(keywordName + `["']?\s*(?:=|:|:=|=>|,)\s*["'` + "`" + `]([^"'` + "`" + `\s]{8,})["'` + "`" + `]`), keywords: credentialWords, minEntropy: 3, generic: true},
	{ID: "generic-secret", Description: "hard-coded credential", re: regexp.MustCompile(`^\s*(?:export\s+)?[A-Za-z0-9_]*(?i:password|passwd|secret|token|api_?key|private_?key|access_?key)[A-Za-z0-9_]*\s*=\s*([^\s"'#]{8,})\s*$`), keywords: credentialWords, minEntropy: 3, generic: true},
}

var credentialWords = []string{"pass", "pwd", "secret", "token", "key", "credential"}
