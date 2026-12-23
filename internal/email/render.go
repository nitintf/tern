package email

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"regexp"
	"strings"
	texttemplate "text/template"
)

//go:embed templates
var files embed.FS

// Rendered is a template filled with data.
type Rendered struct {
	Subject string
	HTML    string
	Text    string
}

type parsed struct {
	subject *texttemplate.Template
	html    *htmltemplate.Template
	text    *texttemplate.Template
}

var (
	parsedTemplates = mustParse()
	blankLines      = regexp.MustCompile(`\n{3,}`)
)

// mustParse parses every template at start, so a missing or broken file
// stops the program at once instead of failing the first send.
func mustParse() map[string]parsed {
	out := map[string]parsed{}
	for _, t := range Templates() {
		h, err := files.ReadFile("templates/" + t.name + ".html")
		if err != nil {
			panic(err)
		}
		x, err := files.ReadFile("templates/" + t.name + ".txt")
		if err != nil {
			panic(err)
		}
		out[t.name] = parsed{
			subject: texttemplate.Must(texttemplate.New(t.name + ".subject").Parse(t.subject)),
			html:    htmltemplate.Must(htmltemplate.New(t.name + ".html").Parse(string(h))),
			text:    texttemplate.Must(texttemplate.New(t.name + ".txt").Parse(string(x))),
		}
	}
	return out
}

// Render fills t with data. html/template escapes values in the HTML; a
// URL with an unsafe scheme (javascript:) becomes #ZgotmplZ.
func Render(t Template, data MagicLinkData) (Rendered, error) {
	p, ok := parsedTemplates[t.name]
	if !ok {
		return Rendered{}, fmt.Errorf("email: unknown template %q", t.name)
	}
	var subject, html, text bytes.Buffer
	if err := p.subject.Execute(&subject, data); err != nil {
		return Rendered{}, fmt.Errorf("email: %s subject: %w", t.name, err)
	}
	if err := p.html.Execute(&html, data); err != nil {
		return Rendered{}, fmt.Errorf("email: %s html: %w", t.name, err)
	}
	if err := p.text.Execute(&text, data); err != nil {
		return Rendered{}, fmt.Errorf("email: %s text: %w", t.name, err)
	}
	return Rendered{
		// One line, so a value cannot add mail headers.
		Subject: strings.Join(strings.Fields(subject.String()), " "),
		HTML:    strings.TrimSpace(html.String()),
		Text:    strings.TrimSpace(blankLines.ReplaceAllString(text.String(), "\n\n")) + "\n",
	}, nil
}
