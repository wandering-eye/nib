package nib

// main task data structures

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type Query struct {
	Cmd string
	// leading parts of task UUIDs, as typed. Resolved against the loaded
	// tasks, so a command reaches only the statuses it loads.
	References   []string
	Tags         []string
	AntiTags     []string
	Project      string
	AntiProjects []string
	Due          time.Time
	DateFilter   string
	Priority     string
	// a reference to the task a new one is copied from, set with template:
	TemplateReference string
	Text              string
	IgnoreContext     bool
	// render as JSON instead of the default table, set with --json
	JSON bool
	// any words after the note operator: /
	Note string
}

// reconstruct args string.
func (query Query) String() string {
	var args []string

	args = append(args, query.References...)

	for _, tag := range query.Tags {
		args = append(args, "+"+tag)
	}

	for _, tag := range query.AntiTags {
		args = append(args, "-"+tag)
	}

	if query.Project != "" {
		args = append(args, "project:"+query.Project)
	}

	for _, project := range query.AntiProjects {
		args = append(args, "-project:"+project)
	}

	if !query.Due.IsZero() {
		dueArg := "due"
		if query.DateFilter != "" {
			dueArg += "." + query.DateFilter
		}
		dueArg += ":" + query.Due.Format("2006-01-02")
		args = append(args, dueArg)
	}

	if query.Priority != "" {
		args = append(args, query.Priority)
	}

	if query.TemplateReference != "" {
		args = append(args, "template:"+query.TemplateReference)
	}

	if query.Text != "" {
		args = append(args, "\""+query.Text+"\"")
	}

	return strings.Join(args, " ")
}

func (query Query) PrintContextDescription() {
	var envVarNotification string
	if os.Getenv("NIB_CONTEXT") != "" {
		envVarNotification = " (set by NIB_CONTEXT)"
	}

	if query.String() != "" {
		fmt.Println(colour("33", fmt.Sprintf("Active context%s: %s", envVarNotification, query)))
	}
}

// HasOperators returns true if the query has positive or negative projects/tags,
// dueDate, priorities or template.
func (query Query) HasOperators() bool {
	return (len(query.Tags) > 0 ||
		len(query.AntiTags) > 0 ||
		query.Project != "" ||
		len(query.AntiProjects) > 0 ||
		query.Due != time.Time{} ||
		query.DateFilter != "" ||
		query.Priority != "" ||
		query.TemplateReference != "")
}

func isColourFlag(arg string) bool {
	return arg == COLOUR_KEYWORD || strings.HasPrefix(arg, COLOUR_KEYWORD+"=")
}

// A shell can pass the entire add expression as one argument to protect
// parentheses and globs. Keep separately quoted fields in longer commands intact.
func expandSingleAdd(args []string) []string {
	add := false
	summary := -1
	for i, arg := range args {
		lower := strings.ToLower(arg)
		switch {
		case lower == JSON_KEYWORD || isColourFlag(lower):
			continue
		case !add && lower == CMD_ADD:
			add = true
		case add && summary < 0 && strings.Contains(arg, " "):
			summary = i
		default:
			return args
		}
	}
	if summary < 0 {
		return args
	}

	// Put display flags before a possible note separator. Split on the same
	// separator ParseQuery joins with so repeated spaces survive in notes.
	out := append([]string(nil), args[:summary]...)
	out = append(out, args[summary+1:]...)
	return append(out, strings.Split(args[summary], " ")...)
}

// ParseQuery parses the raw command line typed by the user.
func ParseQuery(args ...string) Query {
	var cmd string

	var references []string

	var tags []string

	var antiTags []string

	var project string

	var antiProjects []string

	var dueDate time.Time

	var dateFilterType string

	var priority string

	var templateReference string

	var words []string

	var notesModeActivated bool

	var notes []string

	var ignoreContext bool

	var outputJSON bool

	// something other than a reference has been parsed -- accept no more
	var referencesExhausted bool

	var dueDateSet bool

	for _, item := range expandSingleAdd(args) {
		lcItem := strings.ToLower(item)

		if notesModeActivated {
			// no more parsing syntax
			notes = append(notes, item)

			continue
		}

		// display flags are consumed before anything else so they can never be
		// mistaken for query text, and with continue so that they do not stop
		// references being parsed
		if lcItem == JSON_KEYWORD {
			outputJSON = true

			continue
		}

		if isColourFlag(lcItem) {
			COLOUR_ENABLED = parseColourFlag(lcItem)

			continue
		}

		if cmd == "" && StrSliceContains(ALL_CMDS, lcItem) {
			cmd = lcItem

			continue
		}

		if !referencesExhausted && isReferenceShaped(item) {
			references = append(references, item)

			continue
		}

		if item == IGNORE_CONTEXT_KEYWORD {
			ignoreContext = true
		} else if item == NOTE_MODE_KEYWORD {
			notesModeActivated = true
		} else if project == "" && strings.HasPrefix(lcItem, "project:") {
			project = lcItem[8:]
			// invalid project filter, but a common mistake and it's obvious what
			// the user really means.
		} else if project == "" && strings.HasPrefix(lcItem, "+project:") {
			project = lcItem[9:]
		} else if strings.HasPrefix(lcItem, "-project:") {
			antiProjects = append(antiProjects, lcItem[9:])
		} else if strings.HasPrefix(lcItem, "due.") || strings.HasPrefix(lcItem, "due:") {
			if dueDateSet {
				ExitUsage("query should only have one due date")
			}
			dateFilterType, dueDate = ParseDueDateArg(lcItem)
			dueDateSet = true
		} else if strings.HasPrefix(lcItem, "template:") {
			templateReference = lcItem[9:]
		} else if len(item) > 1 && lcItem[0:1] == "+" {
			tags = append(tags, lcItem[1:])
		} else if len(item) > 1 && lcItem[0:1] == "-" {
			antiTags = append(antiTags, lcItem[1:])
		} else if priority == "" && IsValidPriority(item) {
			priority = item
		} else {
			words = append(words, item)
		}

		referencesExhausted = true
	}

	// Creating commands never take a reference, so a leading word that only
	// looks like one ("add cafe order", "add 2024 taxes") is part of the summary.
	if StrSliceContains(CREATING_CMDS, cmd) {
		words = append(references, words...)
		references = nil
	}

	return Query{
		Cmd:               cmd,
		References:        references,
		Tags:              tags,
		AntiTags:          antiTags,
		Project:           project,
		AntiProjects:      antiProjects,
		DateFilter:        dateFilterType,
		Due:               dueDate,
		Priority:          priority,
		TemplateReference: templateReference,
		Text:              strings.Join(words, " "),
		Note:              strings.Join(notes, " "),
		IgnoreContext:     ignoreContext,
		JSON:              outputJSON,
	}
}

// parseColourFlag reads --color=never|always. The setting is applied as it is
// parsed rather than returned, because the errors and help printed further
// down the same command line must already honour it.
func parseColourFlag(arg string) bool {
	_, value, hasValue := strings.Cut(arg, "=")
	if !hasValue || value == "" {
		ExitUsage("%s requires a value: never or always", COLOUR_KEYWORD)
	}

	switch value {
	case "never":
		return false
	case "always":
		return true
	}

	ExitUsage("invalid %s value %q: expected never or always", COLOUR_KEYWORD, value)

	return false
}

// Merge applies a context to a new task. Returns new Query, does not mutate.
func (query *Query) Merge(q2 Query) Query {
	// dereference to make a copy of this query
	q := *query

	for _, tag := range q2.Tags {
		if !StrSliceContains(q.Tags, tag) {
			q.Tags = append(q.Tags, tag)
		}
	}

	for _, tag := range q2.AntiTags {
		if !StrSliceContains(q.AntiTags, tag) {
			q.AntiTags = append(q.AntiTags, tag)
		}
	}

	if q2.Project != "" {
		if q.Project != "" && q.Project != q2.Project {
			ExitUsage("could not apply q2, project conflict")
		} else {
			q.Project = q2.Project
		}
	}

	for _, project := range q2.AntiProjects {
		if !StrSliceContains(q.AntiProjects, project) {
			q.AntiProjects = append(q.AntiProjects, project)
		}
	}

	if !q2.Due.IsZero() {
		if !q.Due.IsZero() && q.Due != q2.Due {
			ExitUsage("could not apply q2, date filter conflict")
		} else {
			q.Due = q2.Due
			q.DateFilter = q2.DateFilter
		}
	}

	if q2.Priority != "" {
		if q.Priority != "" {
			ExitUsage("could not apply q2, priority conflict")
		} else {
			q.Priority = q2.Priority
		}
	}

	return q
}
