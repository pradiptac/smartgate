package notification

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/database"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
)

// Channels of a message.
const (
	Email     = "email"
	SMS       = "sms"
	WhatsApp  = "whatsapp"
	phonePush = "push"
)

// Text is what a message says before the facts and links, which GatePass always adds.
type Text struct {
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

// Wording is a message whose text an organization can change. A placeholder is a name in
// braces.
type Wording struct {
	Key string
	// Visitor says that visitors get it. The others go to employees.
	Visitor bool
	Default Text
	// Person says that the message is about one person of a visit.
	Person bool
}

// Keys of the messages. Those about a booking end with what the message is about.
const (
	toTheVisitor = "visitor."
	toTheHost    = "host."

	keyDocumentRejected = toTheVisitor + "document_rejected"
	keyPassReplaced     = toTheVisitor + "pass_replaced"
	keyPassWithdrawn    = toTheVisitor + "pass_withdrawn"
	keyLate             = toTheHost + "late"
)

// Wordings lists the messages in the order in which a visit goes.
var Wordings = []Wording{
	{Key: "visitor.received", Visitor: true, Default: Text{"Visit requested at {organization}", "Your request to visit {host} was sent. We will tell you when they answer."}},
	{Key: "visitor.invited", Visitor: true, Default: Text{"You are invited to {organization}", "{host} invites you to visit. Open the link to see what to bring."}},
	{Key: "visitor.approved", Visitor: true, Default: Text{"Visit approved at {organization}", "Your visit to {host} is approved."}},
	{Key: "visitor.moved", Visitor: true, Default: Text{"New time for your visit to {organization}", "{host} has moved your visit. If the new time does not suit you, change it with the link."}},
	{Key: "visitor.rejected", Visitor: true, Default: Text{"Visit declined at {organization}", "Your visit to {host} was declined."}},
	{Key: "visitor.expired", Visitor: true, Default: Text{"No answer from {organization}", "{host} did not answer in time, so your request has expired. You can book another time."}},
	{Key: "visitor.cancelled", Visitor: true, Default: Text{"Visit cancelled at {organization}", "Your visit to {host} was cancelled."}},
	{Key: keyDocumentRejected, Visitor: true, Default: Text{"Your document for {organization}", "Reception could not accept your identity document. Open the link to see why and to send another."}},
	{Key: "visitor.reminder", Visitor: true, Default: Text{"Your visit to {organization}", "A reminder of your visit to {host}."}},
	{Key: keyPassReplaced, Visitor: true, Person: true, Default: Text{"New pass for {organization}", "Here is a new pass for {person}. An earlier one no longer works."}},
	{Key: keyPassWithdrawn, Visitor: true, Person: true, Default: Text{"Pass withdrawn at {organization}", "The pass of {person} was withdrawn and no longer works. Ask {host} or the reception desk."}},
	{Key: "host.request", Default: Text{"Visit request from {visitor}", "{party} would like to visit you."}},
	{Key: "host.waiting", Default: Text{"Still waiting for an answer: {visitor}", "{party} would like to visit you."}},
	{Key: "host.cancelled", Default: Text{"Visit cancelled: {visitor}", "The visit of {party} was cancelled."}},
	{Key: "host.arrived", Person: true, Default: Text{"{person} has arrived", "{person} has arrived."}},
	{Key: "host.left", Person: true, Default: Text{"{person} has left", "{person} has left."}},
	{Key: keyLate, Person: true, Default: Text{"{person} has not left yet", "{person} should have left by now, and nobody has recorded them leaving."}},
}

// FindWording returns the message with a key.
func FindWording(key string) (Wording, bool) {
	i := slices.IndexFunc(Wordings, func(w Wording) bool { return w.Key == key })
	if i < 0 {
		return Wording{}, false
	}
	return Wordings[i], true
}

// Placeholders lists the names that the message can use.
func (w Wording) Placeholders() []string {
	names := []string{"organization", "location", "host", "visitor", "party", "time"}
	if w.Person {
		names = append(names, "person")
	}
	return names
}

var placeholder = regexp.MustCompile(`\{[^{}]*\}|[{}]`)

// UnknownPlaceholder returns the first thing in braces that the message cannot fill in.
func (w Wording) UnknownPlaceholder(text string) string {
	names := w.Placeholders()
	for _, found := range placeholder.FindAllString(text, -1) {
		if len(found) < 2 || !slices.Contains(names, found[1:len(found)-1]) {
			return found
		}
	}
	return ""
}

// values fills in placeholders. A value that looks like a placeholder stays as it is.
type values map[string]string

func (v values) fill(text string) string {
	pairs := make([]string, 0, 2*len(v))
	for name, value := range v {
		pairs = append(pairs, "{"+name+"}", value)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func (v values) with(name, value string) values {
	v[name] = value
	return v
}

func (t Text) with(v values) Text { return Text{Subject: v.fill(t.Subject), Text: v.fill(t.Text)} }

// about collects what a message can say about a booking.
func about(b db.GetMessageBookingRow) values {
	party := b.VisitorName
	if b.Organization != nil {
		party += " of " + *b.Organization
	}
	if b.People > 1 {
		party += fmt.Sprintf(" and %d more", b.People-1)
	}
	return values{
		"organization": b.TenantName, "location": b.LocationName, "host": b.HostName, "visitor": b.VisitorName, "party": party, "time": when(b),
	}
}

// usual is the text that every organization starts with.
func usual(key string) Text {
	w, _ := FindWording(key)
	return w.Default
}

// wording is the text of an organization for a message, or the usual one.
func wording(ctx context.Context, q *db.Queries, tenantID uuid.UUID, key, channel string) (Text, error) {
	own, err := q.FindMessageTemplate(ctx, db.FindMessageTemplateParams{TenantID: tenantID, EventType: key, Channel: channel})
	if database.IsNotFound(err) {
		return usual(key), nil
	}
	if err != nil {
		return Text{}, fmt.Errorf("find wording: %w", err)
	}
	text := Text{Text: own.Body}
	if own.Subject != nil {
		text.Subject = *own.Subject
	}
	return text, nil
}
